package differential

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Mais campos do TPlayer e do TSkill para a fatia 3d.
const (
	tpCrObject      = 0x2d0
	tpTradeObject   = 0x3b0
	tpTradePartner  = 0x3b4
	tpTradeAccepted = 0x3b8
	skAct           = 20
	skMax           = 24
	skCycle         = 52
)

// Os tipos da fatia 3d: o inventário inicial (Meaning 10–15), containers
// com e sem espaço, o que não se move ou não se leva, o pesado e as camas.
const (
	tiSword    = 200
	tiShield   = 201
	tiJacket   = 202
	tiDress    = 203
	tiBackpack = 204
	tiApple    = 205
	tiBigBag   = 206
	tiStatue   = 207
	tiStone    = 208
	tiBed      = 209
	tiMat      = 210
	tiAnvil    = 211
)

var tiSrv = func() string {
	var body strings.Builder
	for i := 1; i <= 10; i++ {
		fmt.Fprintf(&body, "TypeID = %d\nFlags = {Container}\n", i)
	}
	return strings.Replace(mapObjectsSrv, "TypeID = 99\n", body.String()+"TypeID = 99\n", 1) + `TypeID = 200
Name = "a sword"
Flags = {Take, MovementEvent}
Attributes = {Weight=3500, Meaning=10}
TypeID = 201
Name = "a shield"
Flags = {Take}
Attributes = {Weight=5000, Meaning=11}
TypeID = 202
Name = "a jacket"
Flags = {Take, MovementEvent}
Attributes = {Weight=1200, Meaning=12}
TypeID = 203
Name = "a dress"
Flags = {Take}
Attributes = {Weight=1000, Meaning=13}
TypeID = 204
Name = "a backpack"
Flags = {Container, Take}
Attributes = {Capacity=3, Weight=1800, Meaning=14}
TypeID = 205
Name = "an apple"
Flags = {Cumulative, Take}
Attributes = {Weight=150, Meaning=15}
TypeID = 206
Name = "a pouch"
Flags = {Container, Take, MovementEvent}
Attributes = {Capacity=1, Weight=500}
TypeID = 207
Name = "a statue"
Flags = {Take, Unmove}
Attributes = {Weight=900}
TypeID = 208
Name = "a stone"
Flags = {Unpass}
TypeID = 209
Name = "a bed"
Flags = {Bed, Text, Unpass}
TypeID = 210
Name = "a mat"
Flags = {Bed}
TypeID = 211
Name = "an anvil"
Flags = {Take}
Attributes = {Weight=400000}
`
}()

// Os Env da fatia 3d, com os resultados combinados com os stubs.
func popResult(q *[]result.Result) result.Result {
	if len(*q) == 0 {
		return result.NoError
	}
	v := (*q)[0]
	*q = (*q)[1:]
	return v
}

func (w *tpWorld) Objects() *objectinfo.Info { return w.info }
func (w *tpWorld) Create(con world.Object, t item.ObjectType, value uint32) (world.Object, result.Result) {
	w.rec(map[string]any{"fn": "Create", "con": uint32(con), "type": t.ID(), "value": value})
	if r := popResult(&w.createSeq); r != result.NoError {
		return world.None, r
	}
	if len(w.createRet) == 0 {
		return world.None, result.NoError
	}
	o := w.createRet[0]
	w.createRet = w.createRet[1:]
	return o, result.NoError
}
func (w *tpWorld) Move(cr uint32, obj, dest world.Object, count int32, ignore world.Object) result.Result {
	w.rec(map[string]any{"fn": "Move", "cr": cr, "obj": uint32(obj), "dest": uint32(dest), "count": count})
	return popResult(&w.moveSeq)
}
func (w *tpWorld) CheckInventoryPlace(t item.ObjectType, con, ignore world.Object) result.Result {
	w.rec(map[string]any{"fn": "CheckInventoryPlace", "type": t.ID(), "con": uint32(con), "ignore": uint32(ignore)})
	return popResult(&w.placeSeq)
}
func (w *tpWorld) UseObjects(cr uint32, a, b world.Object) result.Result {
	w.rec(map[string]any{"fn": "UseObjects", "creature": cr, "obj1": uint32(a), "obj2": uint32(b)})
	return w.useCode
}
func (w *tpWorld) SendSetInventory(p *player.Player, pos int32, obj world.Object) {
	w.rec(map[string]any{"fn": "SendSetInventory", "conn": w.conn[p], "pos": pos, "obj": uint32(obj)})
}
func (w *tpWorld) SendCloseTrade(p *player.Player) {
	w.rec(map[string]any{"fn": "SendCloseTrade", "conn": w.conn[p]})
}

type tiWorld struct {
	*tpSkillWorld
	items  []world.Object                    // o que se pode oferecer: corpos, chão, containers
	saved  [][]byte                          // inventários gravados por SaveInventory
	bad    world.Object                      // um objeto que não existe
	pdAddr map[*player.Player]uint32         // a TPlayerData
	own    map[*player.Player][]world.Object // o que cada um carrega
}

func newTIWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *tiWorld {
	t.Helper()
	w := &tiWorld{tpSkillWorld: newTPSkillWorldSrv(t, emu, r, tiSrv), bad: world.Object(8888888),
		pdAddr: map[*player.Player]uint32{}, own: map[*player.Player][]world.Object{}}
	w.log.to = &w.plog.errors // os erros do mapa e do catálogo na ordem dos outros
	for _, fn := range []string{"_Z6Create6Object10ObjectTypem", "_Z4Movem6ObjectS_ibS_",
		"_Z19CheckInventoryPlace10ObjectType6ObjectS0_", "_Z16SendSetInventoryP11TConnectioni6Object",
		"_Z14SendCloseTradeP11TConnection", "_Z10UseObjectsm6ObjectS_", "_Z10SendResultP11TConnection6RESULT"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	w.info = &objectinfo.Info{Store: w.st, Catalog: w.cat, Log: w.plog,
		Creature: func(id uint32) *objectinfo.Creature {
			if p := w.byID[id]; p != nil {
				return &objectinfo.Creature{Object: p.Object, Player: true, Name: p.Name, X: p.Position.X,
					Y: p.Position.Y, Z: p.Position.Z, OpenContainers: p.OpenContainers}
			}
			if w.monsters[id] {
				return &objectinfo.Creature{}
			}
			return nil
		}}
	// os jogadores no mapa, perto uns dos outros, com o corpo e coisas nele
	for _, p := range w.players {
		a := w.addr[p]
		w.pdAddr[p] = w.u32(a + tpData)
		p.Position = world.Point{X: 32004 + r.Int32N(4), Y: 32004 + r.Int32N(4), Z: 7}
		w.write(a+tpPos, append(append(le32(p.Position.X), le32(p.Position.Y)...), le32(p.Position.Z)...))
		con := w.mapCon(p.Position.X, p.Position.Y, p.Position.Z)
		if r.IntN(3) == 0 {
			w.bed(r, p, con)
		}
		if r.IntN(12) != 0 {
			p.Object = w.st.Put(con, w.cat.Type(item.CreatureContainer), p.ID)
			o := call(t, emu, "_Z9SetObject6Object10ObjectTypem", emuclient.Out("u32"), w.objArg(con),
				emuclient.Bytes(le32(item.CreatureContainer)), int(p.ID))
			if world.Object(o.OutInt(0)) != p.Object {
				t.Fatalf("SetObject: Go %d, original %d", p.Object, o.OutInt(0))
			}
			w.sameAll("SetObject", p, o)
			w.write(a+tpCrObject, le32(int32(p.Object)))
			k0 := len(w.items)
			full := r.IntN(4) // 0: o corpo vazio
			for pos := int32(1); pos <= 10; pos++ {
				b := w.add(p.Object, pos, false)
				if full != 0 && r.IntN(2) == 0 {
					w.fill(r, b, 0, []int32{tiSword, tiShield, tiJacket, tiDress, tiBackpack, tiBackpack, tiApple,
						tiBigBag, 100, 102, 105, tiStatue, tiAnvil}[r.IntN(13)])
				}
			}
			w.own[p] = append([]world.Object{}, w.items[k0:]...)
		}
		if r.IntN(3) == 0 { // o chão em volta
			for k := 1 + r.IntN(3); k > 0; k-- {
				c := w.mapCon(p.Position.X+r.Int32N(3)-1, p.Position.Y+r.Int32N(3)-1, 7)
				w.fill(r, c, 0, []int32{tiSword, tiShield, tiBackpack, tiApple, tiBigBag, tiStatue, tiStone, tiAnvil, 111,
					101}[r.IntN(10)])
			}
		}
		if r.IntN(15) == 0 { // sem CARRYSTRENGTH
			p.Skills.Skills[skill.NrCarry] = nil
			w.write(a+tpSkillBase+4*skill.NrCarry, le32(0))
		}
		w.setSkills(r, p)
		if r.IntN(3) == 0 {
			p.Data.LastLogoutTime = []int32{0, int32(plEmuNow) - r.Int32N(20000), int32(plEmuNow) - r.Int32N(200000),
				int32(plEmuNow) + r.Int32N(100), int32(plEmuNow) - 899, int32(plEmuNow) - 900, int32(plEmuNow) - 14,
				int32(plEmuNow) - 30 - r.Int32N(300), int32(plEmuNow) - 1000 - r.Int32N(2000)}[r.IntN(9)]
			w.write(w.pdAddr[p]+pdLastLogout, le32(p.Data.LastLogoutTime))
		}
	}
	for _, p := range w.players {
		for _, rt := range []player.Right{player.RightZeroCapacity, player.RightUnlimitedCapacity} {
			if r.IntN(6) == 0 {
				w.rights[fmt.Sprintf("%d:%d", p.ID, rt)] = true
			}
		}
		w.randomTrade(r, p)
	}
	w.pushQM()
	return w
}

func (w *tiWorld) mapCon(x, y, z int32) world.Object {
	con := w.st.MapContainer(x, y, z)
	w.same("GetMapContainer", call(w.t, w.emu, "_Z15GetMapContaineriii", emuclient.Out("u32"), x, y, z))
	return con
}

func (w *tiWorld) objArg(o world.Object) any { return emuclient.Bytes(le32(int32(o))) }

// add põe um objeto do tipo tp no fim de con nos dois lados.
func (w *tiWorld) add(con world.Object, tp int32, offer bool) world.Object {
	t := w.t
	obj := w.st.Append(con, w.cat.Type(tp))
	o := call(t, w.emu, "_Z12AppendObject6Object10ObjectType", emuclient.Out("u32"), w.objArg(con), emuclient.Bytes(le32(tp)))
	if world.Object(o.OutInt(0)) != obj {
		t.Fatalf("AppendObject: Go %d, original %d", obj, o.OutInt(0))
	}
	w.same("AppendObject", o)
	if offer {
		w.items = append(w.items, obj)
	}
	return obj
}

func (w *tiWorld) setAttr(obj world.Object, a item.InstanceAttribute, v uint32) {
	w.st.SetAttribute(obj, a, v)
	w.same("setAttribute", call(w.t, w.emu, "_ZN6Object12setAttributeE17INSTANCEATTRIBUTEm", w.objArg(obj), int32(a), v))
}

// fill põe em con um objeto do tipo tp (e, num container, coisas dentro).
func (w *tiWorld) fill(r *rand.Rand, con world.Object, depth int, tp int32) {
	obj := w.add(con, tp, true)
	switch tp {
	case tiApple, 102:
		w.setAttr(obj, item.InstanceAmount, uint32(1+r.IntN(30)))
	case tiBackpack, tiBigBag, 100:
		if depth < 2 {
			for n := r.IntN(5); n > 0; n-- {
				w.fill(r, obj, depth+1, []int32{tiSword, tiApple, tiBackpack, tiBigBag, 105, tiDress}[r.IntN(6)])
			}
		}
	}
}

// bed põe uma cama (com o nome do jogador, outro, nenhum, ou sem texto) no
// campo.
func (w *tiWorld) bed(r *rand.Rand, p *player.Player, con world.Object) {
	if r.IntN(2) == 0 {
		w.add(con, []int32{110, tiStone, tiApple}[r.IntN(3)], false)
	}
	if r.IntN(5) == 0 {
		w.add(con, tiMat, false)
		return
	}
	b := w.add(con, tiBed, false)
	switch r.IntN(5) {
	case 0:
		return // sem texto
	case 1:
		w.setAttr(b, item.InstanceTextString, w.addText("Somebody Else"))
	case 2:
		w.setAttr(b, item.InstanceTextString, w.addText(strings.ToUpper(p.Name)))
	default:
		w.setAttr(b, item.InstanceTextString, w.addText(p.Name))
	}
}

func (w *tiWorld) addText(s string) uint32 {
	n := w.st.AddText(s)
	o := call(w.t, w.emu, "_Z16AddDynamicStringPc", emuclient.Str(s))
	if o.EAX != n {
		w.t.Fatalf("AddDynamicString: Go %d, original %d", n, o.EAX)
	}
	w.same("AddDynamicString", o)
	return n
}

// setSkill escreve campos de um skill nos dois lados.
func (w *tiWorld) setSkill(s *skill.Skill, off int, v int32) {
	switch off {
	case skAct:
		s.Act = v
	case skMax:
		s.Max = v
	case skCycle:
		s.Cycle = v
	}
	w.write(w.skAddr[s]+uint32(off), le32(v))
}

// setSkills sorteia a força de carga, vida, mana, alma e a comida.
func (w *tiWorld) setSkills(r *rand.Rand, p *player.Player) {
	sk := p.Skills.Skills
	if c := sk[skill.NrCarry]; c != nil {
		w.setSkill(c, skAct, []int32{0, 50, 100, 150, 400, 5000}[r.IntN(6)])
	}
	for _, nr := range []int{skill.NrHitpoints, skill.NrMana, skill.NrSoulpoints} {
		m := []int32{100, 200, 1000}[r.IntN(3)]
		w.setSkill(sk[nr], skMax, m)
		w.setSkill(sk[nr], skAct, r.Int32N(m+1))
	}
	w.setSkill(sk[skill.NrFed], skCycle, []int32{0, 1, 2, 3, 4, 100, 1199, 3000}[r.IntN(8)])
}

// offer é um objeto para oferecer: do corpo, do chão, NONE ou (se bad)
// um que não existe.
func (w *tiWorld) offer(r *rand.Rand, bad bool) world.Object {
	switch {
	case bad && r.IntN(25) == 0:
		return w.bad
	case r.IntN(8) == 0 || len(w.items) == 0:
		return world.None
	}
	return w.items[r.IntN(len(w.items))]
}

// offerOf é, metade das vezes, algo que p carrega.
func (w *tiWorld) offerOf(r *rand.Rand, p *player.Player) world.Object {
	if own := w.own[p]; len(own) > 0 && r.IntN(2) == 0 {
		return own[r.IntN(len(own))]
	}
	return w.offer(r, false)
}

// limitCarry põe a força de carga de quem recebe uma das ofertas no peso
// que ele teria (o limite exato, quando o peso é múltiplo de 100).
func (w *tiWorld) limitCarry(r *rand.Rand, p, q *player.Player) {
	recv, o, leaving := q, p.TradeObject, q.TradeObject
	if r.IntN(2) == 0 {
		recv, o, leaving = p, q.TradeObject, p.TradeObject
	}
	c := recv.Skills.Skills[skill.NrCarry]
	if c == nil || !w.st.Exists(o) {
		return
	}
	quiet := *w.info
	quiet.Log = &mapLog{} // os erros desta conta não contam (nem os do mapa)
	to, scratch := w.log.to, []string{}
	w.log.to = &scratch
	defer func() { w.log.to = to }()
	weight := quiet.InventoryWeight(recv.ID) + quiet.CompleteWeight(o)
	if w.st.Exists(leaving) && quiet.CreatureID(leaving) == recv.ID {
		weight -= quiet.CompleteWeight(leaving)
	}
	w.setSkill(c, skAct, max(0, weight/100+int32(r.IntN(3))-1))
}

// setTrade põe o estado da troca de p nos dois lados.
func (w *tiWorld) setTrade(p *player.Player, obj world.Object, partner uint32, accepted bool) {
	p.TradeObject, p.TradePartner, p.TradeAccepted = obj, partner, accepted
	a := w.addr[p]
	w.write(a+tpTradeObject, le32(int32(obj)))
	w.write(a+tpTradePartner, le32(int32(partner)))
	w.write(a+tpTradeAccepted, []byte{byte(b01(accepted))})
}

func (w *tiWorld) randomTrade(r *rand.Rand, p *player.Player) {
	partner := w.someID(r)
	if r.IntN(10) == 0 {
		partner = 0
	}
	w.setTrade(p, w.offerOf(r, p), partner, r.IntN(3) == 0)
	if q := w.byID[partner]; q != nil && r.IntN(2) == 0 { // o parceiro oferece a p
		w.setTrade(q, w.offerOf(r, q), p.ID, r.IntN(2) == 0)
	}
}

// setInventory põe o inventário gravado de p nos dois lados.
func (w *tiWorld) setInventory(p *player.Player, b []byte) {
	p.Data.Inventory = b
	var ptr uint32
	if b != nil {
		var err error
		if ptr, err = w.emu.Alloc(len(b), b); err != nil {
			w.t.Fatal(err)
		}
	}
	w.write(w.pdAddr[p]+pdInventory, le32(int32(ptr)))
	w.write(w.pdAddr[p]+pdInventorySize, le32(int32(len(b))))
}

// pushQM manda os dados dos stubs, com os resultados combinados.
func (w *tiWorld) pushQM() {
	var rights, invited []string
	for k, v := range w.rights {
		if v {
			rights = append(rights, k)
		}
	}
	for k := range w.invited {
		invited = append(invited, k)
	}
	ints := func(q []result.Result) []int32 {
		out := []int32{}
		for _, v := range q {
			out = append(out, int32(v))
		}
		return out
	}
	objs := []uint32{}
	for _, o := range w.createRet {
		objs = append(objs, uint32(o))
	}
	d := map[string]any{"CheckRight": rights, "GetCreatureID": w.creatures, "Invited": invited,
		"CreateSeq": ints(w.createSeq), "CreateRet": objs, "MoveSeq": ints(w.moveSeq),
		"CheckInventoryPlaceSeq": ints(w.placeSeq)}
	if err := w.emu.QMData(d); err != nil {
		w.t.Fatal(err)
	}
	if err := w.emu.QMSet(map[string]int{"UseObjects": int(w.useCode)}); err != nil {
		w.t.Fatal(err)
	}
}

// compareAll confere de todos as trocas e o inventário gravado, e o mapa.
func (w *tiWorld) compareAll(where string) {
	t := w.t
	t.Helper()
	for _, p := range w.players {
		a := w.addr[p]
		b, err := w.emu.Read(a+tpTradeObject, 9)
		if err != nil {
			t.Fatal(err)
		}
		g := [3]uint32{binary.LittleEndian.Uint32(b), binary.LittleEndian.Uint32(b[4:]), uint32(b[8])}
		e := [3]uint32{uint32(p.TradeObject), p.TradePartner, uint32(b01(p.TradeAccepted))}
		if g != e {
			t.Fatalf("%s: troca de %d Go %v, original %v (objeto, parceiro, aceita)", where, p.ID, e, g)
		}
		if p.Data == nil { // sem PlayerData nesta operação
			continue
		}
		pd := w.pdAddr[p]
		ptr, n := w.u32(pd+pdInventory), w.u32(pd+pdInventorySize)
		var inv []byte
		if ptr != 0 {
			if inv, err = w.emu.Read(ptr, int(n)); err != nil {
				t.Fatal(err)
			}
		}
		if (ptr == 0) != (p.Data.Inventory == nil) || !bytes.Equal(inv, p.Data.Inventory) {
			t.Fatalf("%s: inventário de %d Go %x, original %x (ptr %#x)", where, p.ID, p.Data.Inventory, inv, ptr)
		}
		if ptr == 0 && n != 0 {
			t.Fatalf("%s: inventário de %d sem dados com tamanho %d", where, p.ID, n)
		}
	}
	w.compareState(where)
}

func (w *tiWorld) op(r *rand.Rand, where string) {
	t := w.t
	p := w.players[r.IntN(len(w.players))]
	a := w.addr[p]
	if d := p.Data; r.IntN(25) == 0 { // sem PlayerData nesta operação
		p.Data = nil
		w.write(a+tpData, le32(0))
		defer func() {
			p.Data = d
			w.write(a+tpData, le32(int32(w.pdAddr[p])))
		}()
	}
	switch r.IntN(14) {
	case 0, 1: // SaveInventory
		where += " SaveInventory"
		o := call(t, w.emu, "_ZN7TPlayer13SaveInventoryEv", a)
		p.SaveInventory()
		w.sameAll(where, p, o)
		if p.Data != nil && p.Data.Inventory != nil {
			w.saved = append(w.saved, p.Data.Inventory)
		}
	case 2, 3: // LoadInventory
		def := r.IntN(4) != 0
		switch k := r.IntN(6); {
		case p.Data == nil:
		case k <= 1 || len(w.saved) == 0:
			w.setInventory(p, nil)
			if r.IntN(2) == 0 { // o inventário inicial: sem vocação
				p.Profession = 0
				w.write(a+tpProf, []byte{0})
			}
		case k == 2: // truncado
			b := w.saved[r.IntN(len(w.saved))]
			w.setInventory(p, append([]byte{}, b[:1+r.IntN(len(b))]...))
		case k == 3: // posições sem objetos
			w.setInventory(p, []byte{byte(1 + r.IntN(10)), 0xff, 0xff, byte(1 + r.IntN(10)), 0xff, 0xff, 0xff})
		default:
			w.setInventory(p, w.saved[r.IntN(len(w.saved))])
		}
		if p.Data != nil && p.Object == world.None && p.Data.Inventory != nil {
			w.setInventory(p, nil) // LoadObjects num container NONE: indefinido
		}
		w.createSeq, w.createRet = nil, nil
		for k := 0; k < 5; k++ {
			if r.IntN(12) == 0 {
				w.createSeq = append(w.createSeq, []result.Result{result.NoRoom, result.Error, result.ContainerFull}[r.IntN(3)])
			} else {
				w.createSeq = append(w.createSeq, result.NoError)
			}
			o := world.None
			if r.IntN(2) == 0 && len(w.items) > 0 {
				o = w.items[r.IntN(len(w.items))]
			}
			w.createRet = append(w.createRet, o)
		}
		w.pushQM()
		where += fmt.Sprintf(" LoadInventory(%v)", def)
		o := call(t, w.emu, "_ZN7TPlayer13LoadInventoryEb", a, b01(def))
		p.LoadInventory(def)
		w.sameAll(where, p, o)
	case 4, 5: // InspectTrade
		own := r.IntN(2) == 0
		pos := []int32{0, 1, 2, 3, 5, 8, 20, -1}[r.IntN(8)]
		where += fmt.Sprintf(" InspectTrade(%v,%d)", own, pos)
		o := call(t, w.emu, "_ZN7TPlayer12InspectTradeEbi", emuclient.Out("u32"), a, b01(own), int(pos))
		got := p.InspectTrade(own, pos)
		if world.Object(o.OutInt(0)) != got {
			t.Fatalf("%s: Go %d, original %d", where, got, o.OutInt(0))
		}
		w.sameAll(where, p, o)
	case 6, 7, 8: // AcceptTrade
		if r.IntN(8) == 0 {
			w.setTrade(p, w.offer(r, true), p.TradePartner, p.TradeAccepted)
		}
		if q := w.byID[p.TradePartner]; q != nil && r.IntN(2) == 0 {
			w.setTrade(q, w.offer(r, true), p.ID, r.IntN(3) != 0)
		}
		if r.IntN(3) == 0 { // uma troca que chega aos Move: cada um oferece o que carrega
			if q := w.players[r.IntN(len(w.players))]; q != p && len(w.own[p]) > 0 && len(w.own[q]) > 0 {
				w.setTrade(p, w.own[p][r.IntN(len(w.own[p]))], q.ID, false)
				w.setTrade(q, w.own[q][r.IntN(len(w.own[q]))], p.ID, true)
			}
		}
		if q := w.byID[p.TradePartner]; q != nil && r.IntN(3) == 0 {
			w.limitCarry(r, p, q)
		}
		w.placeSeq, w.moveSeq = nil, nil
		for k := 0; k < 25; k++ {
			if r.IntN(3) == 0 {
				w.placeSeq = append(w.placeSeq, []result.Result{result.WrongClothes, result.HandsNotFree, result.NoRoom}[r.IntN(3)])
			} else {
				w.placeSeq = append(w.placeSeq, result.NoError)
			}
		}
		for k := 0; k < 4; k++ {
			if r.IntN(4) == 0 {
				w.moveSeq = append(w.moveSeq, []result.Result{result.NoRoom, result.TooHeavy, result.Error}[r.IntN(3)])
			} else {
				w.moveSeq = append(w.moveSeq, result.NoError)
			}
		}
		w.pushQM()
		where += " AcceptTrade"
		o := call(t, w.emu, "_ZN7TPlayer11AcceptTradeEv", a)
		p.AcceptTrade()
		w.sameAll(where, p, o)
		for _, q := range w.players { // uma oferta que não existe não fica para as outras operações
			if q.TradeObject == w.bad {
				w.setTrade(q, world.None, q.TradePartner, q.TradeAccepted)
			}
		}
	case 9: // RejectTrade
		where += " RejectTrade"
		o := call(t, w.emu, "_ZN7TPlayer11RejectTradeEv", a)
		p.RejectTrade()
		w.sameAll(where, p, o)
	case 10: // Regenerate
		w.useCode = result.NoError
		if r.IntN(5) == 0 {
			w.useCode = []result.Result{result.NotUsable, result.Error}[r.IntN(2)]
		}
		w.pushQM()
		where += " Regenerate"
		o := call(t, w.emu, "_ZN7TPlayer10RegenerateEv", a)
		p.Regenerate()
		w.sameAll(where, p, o)
		w.compareSkills(where, p)
	case 11, 12: // uma troca nova
		w.randomTrade(r, p)
		return
	case 13: // os skills, os direitos e a vocação mudam
		w.setSkills(r, p)
		for _, rt := range []player.Right{player.RightZeroCapacity, player.RightUnlimitedCapacity} {
			w.rights[fmt.Sprintf("%d:%d", p.ID, rt)] = r.IntN(5) == 0
		}
		p.Profession = []uint8{0, 0, 1, 12}[r.IntN(4)]
		w.write(a+tpProf, []byte{p.Profession})
		w.pushQM()
		return
	}
	w.compareAll(where)
}

func TestTPlayerTradeAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 60
	if testing.Short() {
		worlds = 6
	}
	inShards(t, 3, worlds, 241, 242, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newTIWorld(t, emu, r)
			w.compareAll(fmt.Sprintf("mundo %d início", k))
			for n := 0; n < 200; n++ {
				w.op(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
