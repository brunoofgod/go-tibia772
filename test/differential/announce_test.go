package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/application/itemaction"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O que os anúncios leem da criatura, do jogador e da conexão.
const (
	opVtable     = 0x08127be8 // _ZTV9TCreature + 8
	opMoveStim   = 0x080c15c0 // TCreature::CreatureMoveStimulus (o slot 0x24)
	opName       = 0x214
	opKnowing    = 0x2bc
	opConn       = 0x318
	opDepot      = 0x39c
	opDepotSpace = 0x3a4
	opOpen       = 0xca0
	opConnSize   = 0x4824
	opConnState  = 0x4820
	opLamp       = 116
	opNoObject   = world.Object(7777777)
)

// opSrv são os tipos de mapObjectsSrv, as posições do corpo (1–10) e uma
// lâmpada (LIGHT).
var opSrv = strings.Replace(mapObjectsSrv, "TypeID = 0\nFlags = {Container}\n", "TypeID = 0\nFlags = {Container}\n"+func() string {
	var b strings.Builder
	for i := 1; i <= 10; i++ {
		fmt.Fprintf(&b, "TypeID = %d\nFlags = {Container}\n", i)
	}
	return b.String()
}(), 1) + "TypeID = 116\nName = \"a lamp\"\nFlags = {Light, Take}\nAttributes = {Brightness=3, LightColor=215}\n"

type opLog struct{ w *opWorld }

func (l opLog) Error(s string) { l.w.errs = append(l.w.errs, s) }
func (l opLog) Print(level int32, text string) {
	l.w.rec(map[string]any{"fn": "print", "level": level, "text": fromLatin1(text)})
}
func (l opLog) Log(file, text string) { l.w.t.Fatalf("Log inesperado: %s %s", file, text) }

// opEnv é o Env dos jogadores: só o Store (SetOpenContainer).
type opEnv struct {
	player.Env
	w *opWorld
}

func (e opEnv) Store() *world.Store { return e.w.st }

// Round e Milliseconds são RoundNr e ServerMilliseconds.
func (e opEnv) Round() uint32        { return e.w.round }
func (e opEnv) Milliseconds() uint32 { return e.w.ms }

// CheckRight é o CheckRight real (os direitos na memória do TPlayer).
func (e opEnv) CheckRight(id uint32, right player.Right) bool {
	return e.w.info.CheckRight(id, int32(right))
}

type opWorld struct {
	*crWorld
	pl        map[*creature.Creature]*player.Player
	connOf    map[*creature.Creature]uint32
	conns     []uint32
	connState map[uint32]int32
	known     map[*creature.KnownCreature]uint32 // o endereço de cada entrada
	trade     map[*player.Player]world.Object
	seed      uint32
	worldType int32
	moveSeq   []int32                     // o que cada MovePossible devolve (vazia: true)
	eventSeq  map[string][]int32          // o que cada evento lança (vazia: nada)
	peaceful  map[*creature.Creature]bool // IsPeaceful
	rights    map[*creature.Creature]*[objectinfo.NumRightBytes]byte
	info      objectinfo.Info
	op        *itemaction.Operator
	all       []world.Object                       // os objetos (sem os campos)
	boxes     []world.Object                       // os containers (caixas e posições do corpo)
	grounds   []world.Object                       // os campos usados
	body      func(r *rand.Rand, cob world.Object) // o corpo de um jogador (nil: o sorteio de newOpWorld)
	cluster   bool                                 // as criaturas juntas (num quadrado de 4)
	extraQM   map[string]any                       // mais dados para os stubs (os testes que estendem o mundo)
	ms        uint32                               // ServerMilliseconds
}

func (w *opWorld) rec(m map[string]any) { w.calls = append(w.calls, canon(m)) }

func connU32(conn any) uint32 {
	if conn == nil {
		return 0
	}
	return conn.(uint32)
}

// Sender.
func (w *opWorld) SendMoveCreature(conn any, id uint32, x, y, z int32) {
	w.rec(map[string]any{"fn": "SendMoveCreature", "conn": connU32(conn), "id": id, "x": x, "y": y, "z": z})
}
func (w *opWorld) sendID(fn string, conn any, id uint32) {
	w.rec(map[string]any{"fn": fn, "conn": connU32(conn), "id": id})
}
func (w *opWorld) SendCreatureHealth(conn any, id uint32) { w.sendID("SendCreatureHealth", conn, id) }
func (w *opWorld) SendCreatureLight(conn any, id uint32)  { w.sendID("SendCreatureLight", conn, id) }
func (w *opWorld) SendCreatureOutfit(conn any, id uint32) { w.sendID("SendCreatureOutfit", conn, id) }
func (w *opWorld) SendCreatureSpeed(conn any, id uint32)  { w.sendID("SendCreatureSpeed", conn, id) }
func (w *opWorld) SendCreatureSkull(conn any, id uint32)  { w.sendID("SendCreatureSkull", conn, id) }
func (w *opWorld) SendCreatureParty(conn any, id uint32)  { w.sendID("SendCreatureParty", conn, id) }
func (w *opWorld) sendField(fn string, conn any, x, y, z int32, obj world.Object) {
	w.rec(map[string]any{"fn": fn, "conn": connU32(conn), "x": x, "y": y, "z": z, "obj": uint32(obj)})
}
func (w *opWorld) SendAddField(conn any, x, y, z int32, obj world.Object) {
	w.sendField("SendAddField", conn, x, y, z, obj)
}
func (w *opWorld) SendChangeField(conn any, x, y, z int32, obj world.Object) {
	w.sendField("SendChangeField", conn, x, y, z, obj)
}
func (w *opWorld) SendDeleteField(conn any, x, y, z int32, obj world.Object) {
	w.sendField("SendDeleteField", conn, x, y, z, obj)
}
func (w *opWorld) sendWin(fn string, conn any, win int32, obj world.Object) {
	w.rec(map[string]any{"fn": fn, "conn": connU32(conn), "window": win, "obj": uint32(obj)})
}
func (w *opWorld) SendCreateInContainer(conn any, win int32, obj world.Object) {
	w.sendWin("SendCreateInContainer", conn, win, obj)
}
func (w *opWorld) SendChangeInContainer(conn any, win int32, obj world.Object) {
	w.sendWin("SendChangeInContainer", conn, win, obj)
}
func (w *opWorld) SendDeleteInContainer(conn any, win int32, obj world.Object) {
	w.sendWin("SendDeleteInContainer", conn, win, obj)
}
func (w *opWorld) SendSetInventory(conn any, pos int32, obj world.Object) {
	w.rec(map[string]any{"fn": "SendSetInventory", "conn": connU32(conn), "pos": pos, "obj": uint32(obj)})
}
func (w *opWorld) SendDeleteInventory(conn any, pos int32) {
	w.rec(map[string]any{"fn": "SendDeleteInventory", "conn": connU32(conn), "pos": pos})
}
func (w *opWorld) SendGraphicalEffect(conn any, x, y, z, effect int32) {
	w.rec(map[string]any{"fn": "SendGraphicalEffect", "conn": connU32(conn), "x": x, "y": y, "z": z, "effect": effect})
}
func (w *opWorld) SendTextualEffect(conn any, x, y, z, color int32, text string) {
	w.rec(map[string]any{"fn": "SendTextualEffect", "conn": connU32(conn), "x": x, "y": y, "z": z, "color": color,
		"text": fromLatin1(text)})
}
func (w *opWorld) SendMissileEffect(conn any, x1, y1, z1, x2, y2, z2, missile int32) {
	w.rec(map[string]any{"fn": "SendMissileEffect", "conn": connU32(conn), "x1": x1, "y1": y1, "z1": z1, "x2": x2, "y2": y2,
		"z2": z2, "missile": missile})
}
func (w *opWorld) SendCloseTrade(conn any) {
	w.rec(map[string]any{"fn": "SendCloseTrade", "conn": connU32(conn)})
}
func (w *opWorld) SendMessage(conn any, mode int32, text string) {
	w.rec(map[string]any{"fn": "SendMessage", "conn": connU32(conn), "mode": mode, "text": fromLatin1(text)})
}
func (w *opWorld) SendCloseContainer(conn any, win int32) {
	w.rec(map[string]any{"fn": "SendCloseContainer", "conn": connU32(conn), "window": win})
}
func (w *opWorld) SendContainer(conn any, win int32) {
	w.rec(map[string]any{"fn": "SendContainer", "conn": connU32(conn), "window": win})
}

// Conns.
func (w *opWorld) State(conn any) int32 { return w.connState[connU32(conn)] }
func (w *opWorld) IsVisible(conn any, x, y, z int32) bool {
	a := connU32(conn)
	w.rec(map[string]any{"fn": "IsVisible", "conn": a, "x": x, "y": y, "z": z})
	return opVisible(a, x, y, z, w.seed)
}

// opVisible é a conta do stub de IsVisible.
func opVisible(conn uint32, x, y, z int32, seed uint32) bool {
	return (int64(conn)+31*int64(x)+17*int64(y)+7*int64(z)+int64(seed))%4 != 0
}

// Creatures.
func (w *opWorld) CreatureMoveStimulus(c *creature.Creature, id uint32, kind int32) {
	w.rec(map[string]any{"fn": "CreatureMoveStimulus", "cr": w.addr[c], "id": id, "kind": kind})
}
func (w *opWorld) NotifyChangeInventory(c *creature.Creature) {
	w.rec(map[string]any{"fn": "NotifyChangeInventory", "cr": w.addr[c]})
}
func (w *opWorld) InspectTrade(p *player.Player, own bool, pos int32) world.Object {
	w.rec(map[string]any{"fn": "InspectTrade", "cr": w.addr[&p.Creature], "own": b01(own), "pos": pos})
	return w.trade[p]
}
func (w *opWorld) RejectTrade(p *player.Player) {
	w.rec(map[string]any{"fn": "RejectTrade", "cr": w.addr[&p.Creature]})
}
func (w *opWorld) MovePossible(c *creature.Creature, x, y, z int32, execute, jump bool) (bool, result.Result) {
	return w.movePossibleBool(c, x, y, z, execute, jump), result.NoError
}

func (w *opWorld) movePossibleBool(c *creature.Creature, x, y, z int32, execute, jump bool) bool {
	w.rec(map[string]any{"fn": "MovePossible", "cr": w.addr[c], "x": x, "y": y, "z": z, "execute": b01(execute),
		"jump": b01(jump)})
	if len(w.moveSeq) == 0 {
		return true
	}
	return popInt(&w.moveSeq) != 0
}
func (w *opWorld) NotifyCreate(c *creature.Creature) {
	w.rec(map[string]any{"fn": "NotifyCreate", "cr": w.addr[c]})
}
func (w *opWorld) NotifyDelete(c *creature.Creature) {
	w.rec(map[string]any{"fn": "NotifyDelete", "cr": w.addr[c]})
}
func (w *opWorld) NotifyGo(c *creature.Creature) {
	w.rec(map[string]any{"fn": "NotifyGo", "cr": w.addr[c]})
}
func (w *opWorld) NotifyTurn(c *creature.Creature, dest world.Object) {
	w.rec(map[string]any{"fn": "NotifyTurn", "cr": w.addr[c], "dest": uint32(dest)})
}

// Events.
func (w *opWorld) event(name string, args map[string]any) result.Result {
	args["fn"] = name
	w.rec(args)
	q := w.eventSeq[name]
	v := popInt(&q)
	w.eventSeq[name] = q
	return result.Result(v)
}
func (w *opWorld) MovementEvent(obj, start, dest world.Object) result.Result {
	return w.event("MovementEvent", map[string]any{"obj": uint32(obj), "start": uint32(start), "dest": uint32(dest)})
}
func (w *opWorld) CollisionEvent(obj, dest world.Object) result.Result {
	return w.event("CollisionEvent", map[string]any{"obj": uint32(obj), "dest": uint32(dest)})
}
func (w *opWorld) SeparationEvent(obj, start world.Object) result.Result {
	return w.event("SeparationEvent", map[string]any{"obj": uint32(obj), "start": uint32(start)})
}

func (w *opWorld) IsPeaceful(c *creature.Creature) bool {
	w.rec(map[string]any{"fn": "IsPeaceful", "cr": w.addr[c]})
	return w.peaceful[c]
}

func newOpWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *opWorld {
	t.Helper()
	return newOpWorldMap(t, emu, r, opSrv, housesMapDat, nil)
}

// newOpWorldMap é newOpWorld com outros tipos, outro map.dat e pre (os
// campos que o teste põe antes das caixas e das criaturas).
func newOpWorldMap(t *testing.T, emu *emuclient.Client, r *rand.Rand, srv, mapDat string, pre func(w *opWorld)) *opWorld {
	t.Helper()
	w := &opWorld{crWorld: newCrWorldMap(t, emu, r, srv, mapDat), pl: map[*creature.Creature]*player.Player{},
		connOf: map[*creature.Creature]uint32{}, connState: map[uint32]int32{}, known: map[*creature.KnownCreature]uint32{},
		trade: map[*player.Player]world.Object{}, seed: r.Uint32N(1000),
		peaceful: map[*creature.Creature]bool{}, eventSeq: map[string][]int32{}, rights: map[*creature.Creature]*[objectinfo.NumRightBytes]byte{}}
	for _, fn := range []string{"_Z16SendMoveCreatureP11TConnectionmiii", "_Z18SendCreatureHealthP11TConnectionm",
		"_Z17SendCreatureLightP11TConnectionm", "_Z18SendCreatureOutfitP11TConnectionm", "_Z17SendCreatureSpeedP11TConnectionm",
		"_Z17SendCreatureSkullP11TConnectionm", "_Z17SendCreaturePartyP11TConnectionm", "_Z12SendAddFieldP11TConnectioniii6Object",
		"_Z15SendChangeFieldP11TConnectioniii6Object", "_Z15SendDeleteFieldP11TConnectioniii6Object",
		"_Z21SendCreateInContainerP11TConnectioni6Object", "_Z21SendChangeInContainerP11TConnectioni6Object",
		"_Z21SendDeleteInContainerP11TConnectioni6Object", "_Z16SendSetInventoryP11TConnectioni6Object",
		"_Z19SendDeleteInventoryP11TConnectioni", "_Z19SendGraphicalEffectP11TConnectioniiii",
		"_Z17SendTextualEffectP11TConnectioniiiiPc", "_Z17SendMissileEffectP11TConnectioniiiiiii",
		"_Z14SendCloseTradeP11TConnection", "_Z11SendMessageP11TConnectioniPcz", "_Z18SendCloseContainerP11TConnectioni",
		"_Z13SendContainerP11TConnectioni", "_ZN11TConnection9IsVisibleEiii", "_ZN7TPlayer12InspectTradeEbi",
		"_ZN7TPlayer11RejectTradeEv", "_ZN9TCreature20CreatureMoveStimulusEmi", "_ZN9TCreature21NotifyChangeInventoryEv",
		"_Z5printiPcz", "_ZN9TCreature12MovePossibleEiiibb", "_ZN9TCreature10IsPeacefulEv"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	if g := w.u32(opVtable + 0x24); g != opMoveStim {
		t.Fatalf("o slot 0x24 de TCreature é %#x", g)
	}
	w.info = objectinfo.Info{Store: w.st, Catalog: w.cat, Log: w.log, Creature: func(id uint32) *objectinfo.Creature {
		c := w.reg.Get(id)
		if c == nil {
			return nil
		}
		return &objectinfo.Creature{Object: c.Object, Player: c.Type == creature.TypePlayer, Name: c.Name, X: c.Position.X,
			Y: c.Position.Y, Z: c.Position.Z}
	}}
	w.op = &itemaction.Operator{Store: w.st, Catalog: w.cat, Registry: w.reg, Info: &w.info,
		Player: func(c *creature.Creature) *player.Player { return w.pl[c] },
		Conn: func(c *creature.Creature) any {
			if a := w.connOf[c]; a != 0 {
				return a
			}
			return nil
		},
		Races: w.races, WorldType: func() int32 { return w.worldType }, Send: w, Conns: w, Creatures: w, Events: w, Log: opLog{w}}
	// as conexões (algumas fora do jogo)
	for k := 0; k < 4; k++ {
		a, err := emu.Alloc(opConnSize, nil)
		if err != nil {
			t.Fatal(err)
		}
		st := []int32{4, 4, 4, 2, 0, 5}[r.IntN(6)]
		w.write(a+opConnState, le32(st))
		w.conns = append(w.conns, a)
		w.connState[a] = st
	}
	if pre != nil {
		pre(w)
	}
	// alguns campos com caixas (às vezes uma dentro da outra)
	for k := 0; k < 6; k++ {
		x, y := 32000+r.Int32N(32), 32000+r.Int32N(32)
		w.mapObject(r, w.ground(x, y), 2)
	}
	// as criaturas: no hash, nas cadeias e (as do andar 7) no mapa
	n := 3 + r.IntN(7)
	for k := 0; k < n; k++ {
		w.addCreature(r, k)
	}
	for _, c := range w.cr {
		if p := w.pl[c]; p != nil {
			w.randomPlayer(r, p)
		}
	}
	w.pushOpQM()
	w.errs, w.calls = nil, nil
	return w
}

// ground é o campo (e o anota).
func (w *opWorld) ground(x, y int32) world.Object {
	con := w.st.MapContainer(x, y, 7)
	w.same("GetMapContainer", call(w.t, w.emu, "_Z15GetMapContaineriii", emuclient.Out("u32"), x, y, 7))
	for _, g := range w.grounds {
		if g == con {
			return con
		}
	}
	w.grounds = append(w.grounds, con)
	return con
}

// put põe um objeto nos dois lados.
func (w *opWorld) put(con world.Object, tp int32, value uint32) world.Object {
	o := call(w.t, w.emu, "_Z9SetObject6Object10ObjectTypem", emuclient.Out("u32"), w.objArg(con), emuclient.Bytes(le32(tp)),
		int(value))
	obj := w.st.Put(con, w.cat.Type(tp), value)
	if world.Object(o.OutInt(0)) != obj {
		w.t.Fatalf("SetObject: Go %d, original %d", obj, o.OutInt(0))
	}
	w.same("SetObject", o)
	w.all = append(w.all, obj)
	if w.cat.Type(tp).HasFlag(item.FlagContainer) && tp != item.CreatureContainer {
		w.boxes = append(w.boxes, obj)
	}
	return obj
}

// mapObject põe em con algumas coisas: moedas, lâmpadas e caixas (com mais
// coisas, até depth).
func (w *opWorld) mapObject(r *rand.Rand, con world.Object, depth int) {
	for k := r.IntN(3); k >= 0; k-- {
		switch r.IntN(3) {
		case 0:
			w.put(con, 102, 0)
		case 1:
			w.put(con, opLamp, 0)
		default:
			b := w.put(con, 100, 0)
			if depth > 0 {
				w.mapObject(r, b, depth-1)
			}
		}
	}
}

// addCreature cria a criatura k: um jogador (às vezes com conexão), um
// monstro ou um NPC.
func (w *opWorld) addCreature(r *rand.Rand, k int) {
	t := w.t
	c := &creature.Creature{Type: creature.TypePlayer}
	var p *player.Player
	id := uint32(1000 + k) // um ID de personagem
	switch r.IntN(5) {
	case 0:
		c.Type, id = creature.TypeMonster, creature.FirstNonplayerID+uint32(k)
	case 1:
		c.Type, id = creature.TypeNPC, creature.FirstNonplayerID+uint32(k)
	default:
		p = &player.Player{Env: opEnv{w: w}, Log: opLog{w}, Data: &player.Data{}}
		c = &p.Creature
		c.Type = creature.TypePlayer
	}
	c.Name = fmt.Sprintf("Cr%d", k)
	c.Position = world.Point{X: 32000 + r.Int32N(32), Y: 32000 + r.Int32N(32), Z: []int32{7, 7, 7, 6}[r.IntN(4)]}
	if w.cluster { // vizinhas umas das outras
		c.Position.X, c.Position.Y = 32010+r.Int32N(4), 32010+r.Int32N(4)
	}
	mem := make([]byte, tpSize)
	binary.LittleEndian.PutUint32(mem, opVtable)
	binary.LittleEndian.PutUint32(mem[rgType:], uint32(c.Type))
	copy(mem[opName:opName+29], c.Name)
	a, err := w.emu.Alloc(len(mem), mem)
	if err != nil {
		t.Fatal(err)
	}
	w.addr[c], w.byAddr[a] = a, c
	w.cr = append(w.cr, c)
	w.writePos(c)
	if p != nil {
		w.pl[c] = p
		if r.IntN(4) != 0 {
			w.connOf[c] = w.conns[r.IntN(len(w.conns))]
			w.write(a+opConn, le32(int32(w.connOf[c])))
		}
	}
	w.same("SetID", call(t, w.emu, "_ZN9TCreature5SetIDEm", a, id))
	w.reg.SetID(c, id)
	w.same("InsertChainCreature", call(t, w.emu, "_Z19InsertChainCreatureP9TCreatureii", a, 0, 0))
	w.reg.InsertChain(c, 0, 0)
	// as conexões que a conhecem
	var prev *creature.KnownCreature
	var prevAddr uint32
	for j := r.IntN(4); j > 0; j-- {
		e := &creature.KnownCreature{State: r.Int32N(3), CreatureID: id, Conn: w.conns[r.IntN(len(w.conns))]}
		ea, err := w.emu.Alloc(16, append(append(le32(e.State), le32(int32(id))...), append(le32(0), le32(int32(e.Conn.(uint32)))...)...))
		if err != nil {
			t.Fatal(err)
		}
		w.known[e] = ea
		if prev == nil {
			c.FirstKnowingConnection = e
			w.write(a+opKnowing, le32(int32(ea)))
		} else {
			prev.Next = e
			w.write(prevAddr+8, le32(int32(ea)))
		}
		prev, prevAddr = e, ea
	}
	if c.Position.Z != 7 {
		return
	}
	cob := w.put(w.ground(c.Position.X, c.Position.Y), item.CreatureContainer, id)
	c.Object = cob
	w.write(a+tcObject, le32(int32(cob)))
	if r.IntN(2) == 0 { // uma caixa a 1 ou 2 campos (o alcance dos containers)
		x, y := c.Position.X+r.Int32N(5)-2, c.Position.Y+r.Int32N(5)-2
		if x >= 32000 && x < 32032 && y >= 32000 && y < 32032 {
			w.mapObject(r, w.put(w.ground(x, y), 100, 0), 1)
		}
	}
	if p == nil {
		return
	}
	if w.body != nil {
		w.body(r, cob)
		return
	}
	for pos := int32(1); pos <= 10; pos++ {
		if r.IntN(2) == 0 {
			w.mapObject(r, w.put(cob, pos, 0), 1)
		}
	}
}

// randomPlayer sorteia as janelas abertas, o depot e a troca.
func (w *opWorld) randomPlayer(r *rand.Rand, p *player.Player) {
	a := w.addr[&p.Creature]
	for i := range p.OpenContainers {
		p.OpenContainers[i] = world.None
		if len(w.boxes) > 0 && r.IntN(2) == 0 {
			p.OpenContainers[i] = w.boxes[r.IntN(len(w.boxes))]
		}
		w.write(a+opOpen+4*uint32(i), le32(int32(p.OpenContainers[i])))
	}
	p.Depot = world.None
	if len(w.boxes) > 0 && r.IntN(4) != 0 {
		p.Depot = w.boxes[r.IntN(len(w.boxes))]
	}
	p.DepotSpace = r.Int32N(100) - 5
	w.write(a+opDepot, le32(int32(p.Depot)))
	w.write(a+opDepotSpace, le32(p.DepotSpace))
	w.trade[p] = world.None
	if r.IntN(3) != 0 {
		w.trade[p] = w.anyObject(r)
	}
}

func (w *opWorld) pushOpQM() {
	trade := map[string]any{}
	for p, o := range w.trade {
		trade[fmt.Sprint(w.addr[&p.Creature])] = uint32(o)
	}
	peaceful := []string{}
	for c, v := range w.peaceful {
		if v {
			peaceful = append(peaceful, fmt.Sprint(w.addr[c]))
		}
	}
	qm := map[string]any{"VisibleSeed": w.seed, "Trade": trade, "Peaceful": peaceful,
		"MovePossibleSeq": append([]int32{}, w.moveSeq...), "MovementEventSeq": append([]int32{}, w.eventSeq["MovementEvent"]...),
		"CollisionEventSeq":  append([]int32{}, w.eventSeq["CollisionEvent"]...),
		"SeparationEventSeq": append([]int32{}, w.eventSeq["SeparationEvent"]...)}
	for k, v := range w.extraQM {
		qm[k] = v
	}
	if err := w.emu.QMData(qm); err != nil {
		w.t.Fatal(err)
	}
}

// anyObject é um objeto que existe (às vezes um campo).
func (w *opWorld) anyObject(r *rand.Rand) world.Object {
	if r.IntN(6) == 0 && len(w.grounds) > 0 {
		return w.grounds[r.IntN(len(w.grounds))]
	}
	return w.all[r.IntN(len(w.all))]
}

// someObject é um objeto que existe, um que não existe ou NONE.
func (w *opWorld) someObject(r *rand.Rand, ground bool) world.Object {
	switch r.IntN(12) {
	case 0:
		return opNoObject
	case 1:
		return world.None
	case 2:
		if ground && len(w.grounds) > 0 {
			return w.grounds[r.IntN(len(w.grounds))]
		}
	}
	return w.all[r.IntN(len(w.all))]
}

func (w *opWorld) someCrID(r *rand.Rand) uint32 {
	if r.IntN(6) == 0 {
		return []uint32{0, 1077, creature.FirstNonplayerID + 77}[r.IntN(3)]
	}
	return w.cr[r.IntN(len(w.cr))].ID
}

func (w *opWorld) coord(r *rand.Rand) (int32, int32, int32) {
	if r.IntN(10) == 0 {
		return []int32{0, 31000, 32040}[r.IntN(3)], 32000 + r.Int32N(32), 7
	}
	return 31996 + r.Int32N(40), 31996 + r.Int32N(40), []int32{7, 7, 6, 8}[r.IntN(4)]
}

// compareOp confere as entradas das conexões e os jogadores.
func (w *opWorld) compareOp(where string) {
	t := w.t
	t.Helper()
	// tudo numa leitura só (readv): as entradas, e de cada jogador o espaço
	// do depot e as janelas
	var regions [][2]uint32
	var checks []func(b []byte)
	for e, a := range w.known {
		e, a := e, a
		regions = append(regions, [2]uint32{a, 4})
		checks = append(checks, func(b []byte) {
			if g := int32(binary.LittleEndian.Uint32(b)); g != e.State {
				t.Fatalf("%s: estado da entrada %#x Go %d, original %d", where, a, e.State, g)
			}
		})
	}
	for c, p := range w.pl {
		c, p := c, p
		a := w.addr[c]
		regions = append(regions, [2]uint32{a + opDepotSpace, 4}, [2]uint32{a + opOpen, uint32(4 * len(p.OpenContainers))})
		checks = append(checks, func(b []byte) {
			if g := int32(binary.LittleEndian.Uint32(b)); g != p.DepotSpace {
				t.Fatalf("%s: DepotSpace de %s Go %d, original %d", where, c.Name, p.DepotSpace, g)
			}
		}, func(b []byte) {
			for i, o := range p.OpenContainers {
				if g := world.Object(binary.LittleEndian.Uint32(b[4*i:])); g != o {
					t.Fatalf("%s: janela %d de %s Go %d, original %d", where, i, c.Name, o, g)
				}
			}
		})
	}
	raw, err := w.emu.ReadV(regions)
	if err != nil {
		t.Fatal(err)
	}
	for i, f := range checks {
		f(raw[i])
	}
}

func (w *opWorld) opStep(r *rand.Rand, where string) {
	t, op := w.t, w.op
	var o emuclient.Result
	kind := func() int32 { return []int32{0, 1, 2, 0, 1, 2, -1, 3, 7}[r.IntN(9)] }
	switch r.IntN(17) {
	case 0:
		id, dest := w.someCrID(r), w.anyObject(r)
		where += fmt.Sprintf(" AnnounceMovingCreature(%d, %d)", id, dest)
		o = call(t, w.emu, "_Z22AnnounceMovingCreaturem6Object", id, w.objArg(dest))
		op.AnnounceMovingCreature(id, dest)
	case 1:
		id, k := w.someCrID(r), []int32{0, 1, 2, 3, 4, 5, 6, 7, -1}[r.IntN(9)]
		where += fmt.Sprintf(" AnnounceChangedCreature(%d, %d)", id, k)
		o = call(t, w.emu, "_Z23AnnounceChangedCreaturemi", id, int(k))
		op.AnnounceChangedCreature(id, k)
	case 2:
		obj, k := w.someObject(r, false), kind()
		where += fmt.Sprintf(" AnnounceChangedField(%d, %d)", obj, k)
		o = call(t, w.emu, "_Z20AnnounceChangedField6Objecti", w.objArg(obj), int(k))
		op.AnnounceChangedField(obj, k)
	case 3:
		obj, k := w.someObject(r, false), kind()
		where += fmt.Sprintf(" AnnounceChangedContainer(%d, %d)", obj, k)
		o = call(t, w.emu, "_Z24AnnounceChangedContainer6Objecti", w.objArg(obj), int(k))
		op.AnnounceChangedContainer(obj, k)
	case 4:
		obj, k := w.someObject(r, false), kind()
		where += fmt.Sprintf(" AnnounceChangedInventory(%d, %d)", obj, k)
		o = call(t, w.emu, "_Z24AnnounceChangedInventory6Objecti", w.objArg(obj), int(k))
		op.AnnounceChangedInventory(obj, k)
	case 5:
		obj, k := w.someObject(r, false), kind()
		where += fmt.Sprintf(" AnnounceChangedObject(%d, %d)", obj, k)
		o = call(t, w.emu, "_Z21AnnounceChangedObject6Objecti", w.objArg(obj), int(k))
		op.AnnounceChangedObject(obj, k)
	case 6:
		x, y, z := w.coord(r)
		e := r.Int32N(30)
		if r.IntN(2) == 0 {
			where += fmt.Sprintf(" AnnounceGraphicalEffect(%d, %d, %d, %d)", x, y, z, e)
			o = call(t, w.emu, "_Z23AnnounceGraphicalEffectiiii", int(x), int(y), int(z), int(e))
			op.AnnounceGraphicalEffect(x, y, z, e)
		} else {
			where += fmt.Sprintf(" GraphicalEffect(%d, %d, %d, %d)", x, y, z, e)
			o = call(t, w.emu, "_Z15GraphicalEffectiiii", int(x), int(y), int(z), int(e))
			op.GraphicalEffectAt(x, y, z, e)
		}
	case 7:
		x, y, z := w.coord(r)
		c, text := r.Int32N(256), []string{"", "12", "-150", "123456789", "1234567890ab"}[r.IntN(5)]
		where += fmt.Sprintf(" AnnounceTextualEffect(%d, %d, %d, %d, %q)", x, y, z, c, text)
		o = call(t, w.emu, "_Z21AnnounceTextualEffectiiiiPc", int(x), int(y), int(z), int(c), emuclient.Str(text))
		op.AnnounceTextualEffect(x, y, z, c, text)
	case 8:
		x1, y1, z1 := w.coord(r)
		x2, y2, z2 := w.coord(r)
		if r.IntN(3) == 0 { // longe
			x2 += 30
		}
		m := r.Int32N(20)
		where += fmt.Sprintf(" AnnounceMissile(%d, %d, %d, %d, %d, %d, %d)", x1, y1, z1, x2, y2, z2, m)
		o = call(t, w.emu, "_Z15AnnounceMissileiiiiiii", int(x1), int(y1), int(z1), int(x2), int(y2), int(z2), int(m))
		op.AnnounceMissile(x1, y1, z1, x2, y2, z2, m)
	case 9:
		id, inv := w.someCrID(r), r.IntN(2) == 0
		if r.IntN(2) == 0 {
			obj := w.anyObject(r)
			where += fmt.Sprintf(" NotifyCreature(%d, %d, %v)", id, obj, inv)
			o = call(t, w.emu, "_Z14NotifyCreaturem6Objectb", id, w.objArg(obj), b01(inv))
			op.NotifyCreature(id, obj, inv)
		} else {
			tp := []int32{102, opLamp, 100, item.CreatureContainer}[r.IntN(4)]
			where += fmt.Sprintf(" NotifyCreature(%d, tipo %d, %v)", id, tp, inv)
			o = call(t, w.emu, "_Z14NotifyCreaturem10ObjectTypeb", id, emuclient.Bytes(le32(tp)), b01(inv))
			op.NotifyCreatureType(id, w.cat.Type(tp), inv)
		}
	case 10:
		obj := w.someObject(r, true)
		if r.IntN(3) != 0 { // quase sempre uma criatura
			var cobs []world.Object
			for _, x := range w.all {
				if w.st.Type(x).IsCreature() {
					cobs = append(cobs, x)
				}
			}
			if len(cobs) > 0 {
				obj = cobs[r.IntN(len(cobs))]
			}
		}
		k, old := []int32{3, 3, 3, 1, 2, 0}[r.IntN(6)], w.someObject(r, true)
		if old == world.None || r.IntN(4) == 0 {
			old = w.anyObject(r)
		}
		where += fmt.Sprintf(" NotifyAllCreatures(%d, %d, %d)", obj, k, old)
		o = call(t, w.emu, "_Z18NotifyAllCreatures6ObjectiS_", w.objArg(obj), int(k), w.objArg(old))
		op.NotifyAllCreatures(obj, k, old)
	case 11:
		obj := w.someObject(r, true)
		if r.IntN(2) == 0 { // o que alguém oferece
			for _, x := range w.trade {
				if x != world.None {
					obj = x
				}
			}
		}
		where += fmt.Sprintf(" NotifyTrades(%d)", obj)
		o = call(t, w.emu, "_Z12NotifyTrades6Object", w.objArg(obj))
		op.NotifyTrades(obj)
	case 12:
		id, obj, delta := w.someCrID(r), w.someObject(r, true), r.Int32N(11)-5
		where += fmt.Sprintf(" NotifyDepot(%d, %d, %d)", id, obj, delta)
		o = call(t, w.emu, "_Z11NotifyDepotm6Objecti", id, w.objArg(obj), int(delta))
		if res := op.NotifyDepot(id, obj, delta); res != result.NoError {
			if o.Thrown == nil || o.Thrown.Type != "_ZTI6RESULT" || o.ThrownText() != fmt.Sprint(int(res)) {
				t.Fatalf("%s: Go lança %d, original %+v", where, res, o.Thrown)
			}
			o.Thrown = nil
		}
	case 13:
		con, force := w.someObject(r, true), r.IntN(2) == 0
		if r.IntN(2) == 0 && len(w.boxes) > 0 {
			con = w.boxes[r.IntN(len(w.boxes))]
		}
		where += fmt.Sprintf(" CloseContainer(%d, %v)", con, force)
		o = call(t, w.emu, "_Z14CloseContainer6Objectb", w.objArg(con), b01(force))
		op.CloseContainer(con, force)
	case 14:
		obj, e := w.someObject(r, true), r.Int32N(30)
		where += fmt.Sprintf(" GraphicalEffect(%d, %d)", obj, e)
		o = call(t, w.emu, "_Z15GraphicalEffect6Objecti", w.objArg(obj), int(e))
		op.GraphicalEffect(obj, e)
	case 15:
		obj, c := w.someObject(r, true), r.Int32N(256)
		text := []string{"", "7", "-25", "123456789", "1234567890ab"}[r.IntN(5)]
		where += fmt.Sprintf(" TextualEffect(%d, %d, %q)", obj, c, text)
		o = call(t, w.emu, "_Z13TextualEffect6ObjectiPcz", w.objArg(obj), int(c), emuclient.Str(text))
		op.TextualEffect(obj, c, text)
	case 16:
		from, to, m := w.someObject(r, true), w.someObject(r, true), r.Int32N(20)
		where += fmt.Sprintf(" Missile(%d, %d, %d)", from, to, m)
		o = call(t, w.emu, "_Z7Missile6ObjectS_i", w.objArg(from), w.objArg(to), int(m))
		op.Missile(from, to, m)
	}
	w.same(where, o)
	w.compareOp(where)
	if r.IntN(15) == 0 { // as janelas, o depot e as trocas de novo
		for _, c := range w.cr {
			if p := w.pl[c]; p != nil {
				w.randomPlayer(r, p)
			}
		}
		w.pushOpQM()
	}
}

func TestAnnounceAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 40
	if testing.Short() {
		worlds = 4
	}
	inShards(t, 2, worlds, 281, 282, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newOpWorld(t, emu, r)
			for n := 0; n < 200; n++ {
				w.opStep(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
