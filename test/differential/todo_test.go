package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// A fila de ações de cract.c: ToDoClear, ToDoStop, ToDoAdd, ToDoStart,
// ToDoYield, ToDoWait, ToDoTalk, ToDoChangeState, ToDoRotate, ToDoAttack e
// CalculateDelay (fatia 1), o caminho (2), as ações com objetos (3) e a
// execução (4: Execute, Go, Rotate, Use, Turn, Attack; 5: Move, Trade) e os
// avisos (6: SetOnMap, DelOnMap, Notify*, CreatureMoveStimulus), no mundo do
// ataque, com o aviso ao cliente, o estado dos NPCs e as operações como
// stubs; as strings dinâmicas são as de verdade.

const (
	tcToDoList = 0x2d4 // vector<TToDoEntry>: +8 o primeiro índice, +0xc o espaço, +0x30 os dados
	toDoSize   = 24
)

type tqWorld struct {
	*atWorld
	crFields [][2]int32 // os campos com objetos de criatura
	// os resultados das operações (0: não lança)
	useSeq, turnSeq, talkSeq, invSeq, conSeq, mergeSeq []int32
	bodyCon                                            map[string]world.Object // o stub de GetBodyContainer: "id:pos"
	players                                            map[uint32]bool         // o stub de GetPlayer
	trade                                              map[*creature.Creature][2]uint32
	bags                                               []world.Object // os containers no chão
	coins                                              []world.Object // as moedas (cumulativas), no chão e nas bolsas
	pictures                                           []world.Object
	hooks                                              [][2]int32                  // os campos com parede de gancho
	tradeSet                                           map[*creature.Creature]bool // quem recebeu uma oferta nova nesta operação
	// os avisos
	isHouse   map[string]bool
	exitPos   map[uint16][3]int32
	createSeq []int32
	openCon   map[string]world.Object // "endereço:janela"
	beat      int32
	boosts    []world.Object // as roupas com SKILLBOOST no chão
	lastOps   []string
}

const tpTrade = 0x3b0 // TPlayer: TradeObject, TradePartner, TradeAccepted

func newTQWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *tqWorld {
	t.Helper()
	w := &tqWorld{atWorld: newAtWorldSkip(t, emu, r, map[string]bool{"_ZN9TCreature6ToDoGoEiiibi": true, "_ZN9TCreature7ExecuteEv": true})}
	// os chãos com WAYPOINTS (e alguns sem, bloqueados, em chamas, ou só
	// uma peça sem chão) em volta
	for z := int32(7); z <= 7; z++ {
		for x := int32(32000); x <= 32020; x++ {
			for y := int32(32000); y <= 32020; y++ {
				if w.st.CoordinateFlag(x, y, z, item.FlagBank) {
					continue
				}
				switch k := r.IntN(14); {
				case k < 12:
					w.putType(w.st.MapContainer(x, y, z), []int32{259, 259, 259, 259, 259, 260, 261, 262, 110}[r.IntN(9)])
				case k == 12:
					w.putType(w.st.MapContainer(x, y, z), 240)
				}
				con := w.st.MapContainer(x, y, z)
				switch r.IntN(16) { // uma caixa alta (para subir), uma runa (DISTUSE), paredes com
				// gancho, quadros, moedas, bolsas (com moedas)
				case 0:
					w.putType(con, 263)
				case 1:
					w.putType(con, 264)
				case 2:
					w.putType(con, []int32{266, 267}[r.IntN(2)])
					w.hooks = append(w.hooks, [2]int32{x, y})
				case 3:
					w.pictures = append(w.pictures, w.putLast(con, 268))
				case 4:
					w.coins = append(w.coins, w.putLast(con, 269))
				case 5:
					bag := w.putLast(con, 265)
					w.bags = append(w.bags, bag)
					if r.IntN(2) == 0 {
						w.coins = append(w.coins, w.putLast(bag, 269))
					}
				}
			}
		}
	}
	// objetos de criatura com os IDs das criaturas do hash (para empurrá-las)
	for k := 0; k < 4; k++ {
		x, y := 32001+r.Int32N(18), 32001+r.Int32N(18)
		if w.st.FirstObjectOfType(x, y, 7, w.cat.Type(item.CreatureContainer)) != world.None {
			continue // uma criatura só por campo (o teste não arruma a ordem delas)
		}
		con := w.st.MapContainer(x, y, 7)
		id := w.registered[r.IntN(len(w.registered))].ID
		obj := w.st.Put(con, w.cat.Type(item.CreatureContainer), id)
		w.getCreature[fmt.Sprint(uint32(obj))] = w.addr[w.reg.Get(id)] // o stub de GetCreature(Object)
		o := call(t, emu, "_Z9SetObject6Object10ObjectTypem", emuclient.Out("u32"), w.objArg(con),
			emuclient.Bytes(le32(item.CreatureContainer)), int(id))
		w.same("SetObject", o)
	}
	for x := int32(32000); x <= 32020; x++ {
		for y := int32(32000); y <= 32020; y++ {
			if w.st.FirstObjectOfType(x, y, 7, w.cat.Type(item.CreatureContainer)) != world.None {
				w.crFields = append(w.crFields, [2]int32{x, y})
			}
		}
	}
	w.info.Creature = func(id uint32) *objectinfo.Creature {
		c := w.reg.Get(id)
		if c == nil {
			return nil
		}
		return &objectinfo.Creature{Object: c.Object, Player: c.Type == creature.TypePlayer, Name: c.Name,
			X: c.Position.X, Y: c.Position.Y, Z: c.Position.Z}
	}
	if len(w.coins) == 0 || len(w.bags) == 0 || len(w.pictures) == 0 { // pelo menos um de cada
		con := w.st.MapContainer(32000, 32000, 7)
		w.coins = append(w.coins, w.putLast(con, 269))
		w.bags = append(w.bags, w.putLast(con, 265))
		w.pictures = append(w.pictures, w.putLast(con, 268))
	}
	for _, tp := range []int32{270, 270, 271, 272, 273, 274} {
		w.boosts = append(w.boosts, w.putLast(w.st.MapContainer(32001+r.Int32N(18), 32001+r.Int32N(18), 7), tp))
	}
	w.isHouse, w.exitPos, w.openCon = map[string]bool{}, map[uint16][3]int32{}, map[string]world.Object{}
	for _, c := range append([]world.Object{}, w.coins...) {
		w.setAmount(c, 1+r.Uint32N(100))
	}
	w.bodyCon, w.players, w.trade = map[string]world.Object{}, map[uint32]bool{}, map[*creature.Creature][2]uint32{}
	w.extraQM = func() map[string]any {
		seq := func(q []int32) []int32 { return append([]int32{}, q...) }
		con, pl := map[string]any{}, map[string]any{}
		for k, v := range w.bodyCon {
			con[k] = uint32(v)
		}
		for id, v := range w.players {
			if v {
				pl[fmt.Sprint(id)] = w.addr[w.reg.Get(id)]
			}
		}
		houses, exits, open := []string{}, map[string]any{}, map[string]any{}
		for k, v := range w.isHouse {
			if v {
				houses = append(houses, k)
			}
		}
		for h, p := range w.exitPos {
			exits[fmt.Sprint(h)] = []int32{p[0], p[1], p[2]}
		}
		for k, v := range w.openCon {
			open[k] = uint32(v)
		}
		return map[string]any{"UseSeq": seq(w.useSeq), "TurnSeq": seq(w.turnSeq), "TalkSeq": seq(w.talkSeq),
			"CheckInventoryDestinationSeq": seq(w.invSeq), "CheckContainerDestinationSeq": seq(w.conSeq),
			"MergeSeq": seq(w.mergeSeq), "BodyContainer": con, "GetPlayer": pl, "IsHouse": houses,
			"ExitPosition": exits, "CreateSeq": seq(w.createSeq), "OpenContainer": open}
	}
	w.errs = nil
	for _, fn := range []string{"_Z12SendSnapbackP11TConnection", "_Z14ChangeNPCStateP9TCreatureib",
		"_Z21AnnounceChangedObject6Objecti", "_Z3Usem6ObjectS_h", "_Z4Turnm6Object", "_Z4TalkmiPcS_b",
		"_Z10SendResultP11TConnection6RESULT", "_ZN9TCreature12IdleStimulusEv",
		"_Z25CheckInventoryDestination6ObjectS_b", "_Z25CheckContainerDestination6ObjectS_", "_Z5Mergem6ObjectS_iS_",
		"_Z16GetBodyContainermi", "_Z9GetPlayerm", "_Z14SendTradeOfferP11TConnectionPcb6Object",
		"_ZN7TPlayer16GetOpenContainerEi", "_ZN7TPlayer16SetOpenContainerEi6Object", "_Z7SendRowP11TConnectioni",
		"_Z10SendFloorsP11TConnectionb", "_Z15GetExitPositiontRiS_S_", "_Z6Create6Object10ObjectTypem",
		"_Z14SendFullScreenP11TConnection", "_Z18SendCloseContainerP11TConnectioni", "_Z14SendCloseTradeP11TConnection",
		"_ZN7TPlayer11RejectTradeEv", "_Z16SendPlayerSkillsP11TConnection"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

// O ToDoEnv do teste.
func (w *tqWorld) SendSnapback(c *creature.Creature) {
	w.rec(map[string]any{"fn": "SendSnapback", "conn": w.conn[c]})
}
func (w *tqWorld) AddDynamicString(s string) uint32 { return w.st.AddText(s) }
func (w *tqWorld) DeleteDynamicString(n uint32)     { w.st.DeleteText(n) }
func (w *tqWorld) ChangeNPCState(c *creature.Creature, state int32, stimulus bool) {
	w.rec(map[string]any{"fn": "ChangeNPCState", "cr": w.addr[c], "state": state, "stimulus": b01(stimulus)})
}

// putLast põe um objeto do tipo tp no fim de con (dos dois lados) e o
// devolve.
func (w *tqWorld) putLast(con world.Object, tp int32) world.Object {
	w.putType(con, tp)
	obj := w.st.FirstInContainer(con)
	for w.st.Next(obj) != world.None {
		obj = w.st.Next(obj)
	}
	return obj
}

// setAmount muda a quantidade de obj dos dois lados.
func (w *tqWorld) setAmount(obj world.Object, n uint32) {
	w.st.SetAttribute(obj, item.InstanceAmount, n)
	w.same("setAttribute", call(w.t, w.emu, "_ZN6Object12setAttributeE17INSTANCEATTRIBUTEm",
		emuclient.Bytes(le32(int32(obj))), int32(item.InstanceAmount), n))
}

// O ExecEnv do teste: a altura, o dono, o acesso e a contagem de verdade;
// as operações, as verificações de destino, o corpo, os jogadores, as
// ofertas e o estímulo como stubs; a troca na memória do TPlayer.
func (w *tqWorld) Height(x, y, z int32) int32               { return w.info.Height(x, y, z) }
func (w *tqWorld) ObjectCreatureID(obj world.Object) uint32 { return w.info.CreatureID(obj) }
func (w *tqWorld) DynamicString(n uint32) (string, bool)    { return w.st.Text(n) }
func (w *tqWorld) AnnounceChangedObject(obj world.Object, kind int32) {
	w.rec(map[string]any{"fn": "AnnounceChangedObject", "obj": uint32(obj), "kind": kind})
}
func (w *tqWorld) Use(cr uint32, obj, obj2 world.Object, extra uint8) result.Result {
	w.rec(map[string]any{"fn": "Use", "cr": cr, "obj": uint32(obj), "obj2": uint32(obj2), "extra": extra})
	return result.Result(popInt(&w.useSeq))
}
func (w *tqWorld) Turn(cr uint32, obj world.Object) result.Result {
	w.rec(map[string]any{"fn": "Turn", "cr": cr, "obj": uint32(obj)})
	return result.Result(popInt(&w.turnSeq))
}
func (w *tqWorld) Talk(cr uint32, mode int32, addressee, text *string, check bool) result.Result {
	w.rec(map[string]any{"fn": "Talk", "cr": cr, "mode": mode, "addressee": addressee, "text": text, "check": b01(check)})
	return result.Result(popInt(&w.talkSeq))
}
func (w *tqWorld) SendResult(c *creature.Creature, res result.Result) {
	w.rec(map[string]any{"fn": "SendResult", "conn": w.conn[c], "result": int32(res)})
}
func (w *tqWorld) IdleStimulus(c *creature.Creature) {
	w.rec(map[string]any{"fn": "IdleStimulus", "cr": w.addr[c]})
}
func (w *tqWorld) BodyContainer(id uint32, pos int32) world.Object {
	return w.bodyCon[fmt.Sprintf("%d:%d", id, pos)]
}
func (w *tqWorld) BodyObject(id uint32, pos int32) world.Object {
	return w.body[fmt.Sprintf("%d:%d", id, pos)]
}
func (w *tqWorld) ObjectAccessible(id uint32, obj world.Object, rng int32) bool {
	return w.info.Accessible(id, obj, rng)
}
func (w *tqWorld) CountObjects(obj world.Object) int32 { return w.info.CountAll(obj) }
func (w *tqWorld) CheckInventoryDestination(obj, con world.Object, split bool) result.Result {
	w.rec(map[string]any{"fn": "CheckInventoryDestination", "obj": uint32(obj), "con": uint32(con), "split": b01(split)})
	return result.Result(popInt(&w.invSeq))
}
func (w *tqWorld) CheckContainerDestination(obj, con world.Object) result.Result {
	w.rec(map[string]any{"fn": "CheckContainerDestination", "obj": uint32(obj), "con": uint32(con)})
	return result.Result(popInt(&w.conSeq))
}
func (w *tqWorld) Merge(cr uint32, obj, dest world.Object, count int32, ignore world.Object) result.Result {
	w.rec(map[string]any{"fn": "Merge", "cr": cr, "obj": uint32(obj), "dest": uint32(dest), "count": count,
		"ignore": uint32(ignore)})
	return result.Result(popInt(&w.mergeSeq))
}
func (w *tqWorld) GetPlayer(id uint32) *creature.Creature {
	if !w.players[id] {
		return nil
	}
	return w.reg.Get(id)
}
func (w *tqWorld) PlayerTrade(p *creature.Creature) (world.Object, uint32) {
	t := w.trade[p]
	return world.Object(t[0]), t[1]
}
func (w *tqWorld) SetPlayerTrade(p *creature.Creature, obj world.Object, partner uint32) {
	w.trade[p] = [2]uint32{uint32(obj), partner}
	w.tradeSet[p] = true
}
func (w *tqWorld) SendTradeOffer(c *creature.Creature, name string, own bool, obj world.Object) {
	w.rec(map[string]any{"fn": "SendTradeOffer", "conn": w.conn[c], "name": fromLatin1(name), "own": b01(own),
		"obj": uint32(obj)})
}

// O NotifyEnv do teste: o campo de login e a casa do campo de verdade, o
// resto como stubs.
func (w *tqWorld) SearchLoginField(x, y, z *int32, maxDist int32, player bool) bool {
	return w.info.SearchLoginField(x, y, z, maxDist, player)
}
func (w *tqWorld) IsHouse(x, y, z int32) bool   { return w.st.IsHouse(x, y, z) }
func (w *tqWorld) HouseID(x, y, z int32) uint16 { return w.st.HouseID(x, y, z) }
func (w *tqWorld) ExitPosition(house uint16, x, y, z *int32) {
	w.rec(map[string]any{"fn": "GetExitPosition", "house": house})
	if p, ok := w.exitPos[house]; ok {
		*x, *y, *z = p[0], p[1], p[2]
	}
}
func (w *tqWorld) Create(con world.Object, t item.ObjectType, value uint32) (world.Object, result.Result) {
	w.rec(map[string]any{"fn": "Create", "con": uint32(con), "type": t.ID(), "value": value})
	return world.None, result.Result(popInt(&w.createSeq))
}
func (w *tqWorld) Beat() int32 { return w.beat }
func (w *tqWorld) OpenContainer(p *creature.Creature, window int32) world.Object {
	return w.openCon[fmt.Sprintf("%d:%d", w.addr[p], window)]
}
func (w *tqWorld) SetOpenContainer(p *creature.Creature, window int32, con world.Object) {
	w.rec(map[string]any{"fn": "SetOpenContainer", "cr": w.addr[p], "window": window, "obj": uint32(con)})
}
func (w *tqWorld) RejectTrade(p *creature.Creature) {
	w.rec(map[string]any{"fn": "RejectTrade", "cr": w.addr[p]})
}
func (w *tqWorld) PlayerCheckState(p *creature.Creature) {
	w.rec(map[string]any{"fn": "CheckState", "cr": w.addr[p]})
}
func (w *tqWorld) AnnounceChangedCreature(id uint32, kind int32) { w.AnnounceChanged(id, kind) }
func (w *tqWorld) SendRow(c *creature.Creature, direction int32) {
	w.rec(map[string]any{"fn": "SendRow", "conn": w.conn[c], "direction": direction})
}
func (w *tqWorld) SendFloors(c *creature.Creature, up bool) {
	w.rec(map[string]any{"fn": "SendFloors", "conn": w.conn[c], "up": b01(up)})
}
func (w *tqWorld) SendFullScreen(c *creature.Creature) {
	w.rec(map[string]any{"fn": "SendFullScreen", "conn": w.conn[c]})
}
func (w *tqWorld) SendCloseContainer(c *creature.Creature, window int32) {
	w.rec(map[string]any{"fn": "SendCloseContainer", "conn": w.conn[c], "window": window})
}
func (w *tqWorld) SendCloseTrade(c *creature.Creature) {
	w.rec(map[string]any{"fn": "SendCloseTrade", "conn": w.conn[c]})
}
func (w *tqWorld) SendPlayerSkills(c *creature.Creature) {
	w.rec(map[string]any{"fn": "SendPlayerSkills", "conn": w.conn[c]})
}

// setBeat muda o Beat dos dois lados.
func (w *tqWorld) setBeat(v int32) {
	w.beat = v
	if err := w.emu.WriteGlobalU32("Beat", uint32(v)); err != nil {
		w.t.Fatal(err)
	}
}

// chain põe (in) ou tira c da cadeia do campo dos dois lados.
func (w *tqWorld) chain(c *creature.Creature, in bool) {
	if in {
		o := call(w.t, w.emu, "_Z19InsertChainCreatureP9TCreatureii", w.addr[c], int32(0), int32(0))
		w.reg.InsertChain(c, 0, 0)
		w.same("InsertChainCreature", o)
		return
	}
	o := call(w.t, w.emu, "_Z19DeleteChainCreatureP9TCreature", w.addr[c])
	w.reg.DeleteChain(c)
	w.same("DeleteChainCreature", o)
}

// resetChains refaz as cadeias dos campos dos dois lados (as operações do
// teste mudam a posição das criaturas sem mexer nelas): esvazia cada bloco
// tirando a primeira criatura (posta no bloco) e põe cada criatura na da
// posição dela.
func (w *tqWorld) resetChains() {
	m := w.u32(0x081ee774) // FirstChainCreature: xmin, ymin, dx, dy, dados
	xmin, ymin, dx := int32(w.u32(m)), int32(w.u32(m+4)), int32(w.u32(m+8))
	for i := range w.reg.Blocks() {
		for n := 0; w.reg.Blocks()[i] != 0; n++ {
			if n > 100 {
				var ids []uint32
				for id, k := w.reg.Blocks()[i], 0; id != 0 && k < 10; k++ {
					ids = append(ids, id)
					id = w.reg.Get(id).NextChain
				}
				w.t.Fatalf("resetChains: o bloco %d não esvazia: %v (%s)", i, ids, w.lastOps)
			}
			q := w.reg.Get(w.reg.Blocks()[i])
			pos := q.Position
			q.Position.X, q.Position.Y = (xmin+int32(i)%dx)*16, (ymin+int32(i)/dx)*16
			w.fields(q)
			w.chain(q, false)
			q.Position = pos
			w.fields(q)
		}
	}
	for _, q := range w.registered {
		w.chain(q, true)
	}
}

// compareDAct confere o DAct (os bônus das roupas) dos skills de c.
func (w *tqWorld) compareDAct(where string, c *creature.Creature) {
	for i, s := range c.Skills.Skills {
		b, err := w.emu.Read(w.skAddr[s]+4, 4)
		if err != nil {
			w.t.Fatal(err)
		}
		if g := int32(binary.LittleEndian.Uint32(b)); g != s.DAct {
			w.t.Fatalf("%s: DAct do skill %d Go %d, original %d", where, i, s.DAct, g)
		}
	}
}

// randomTrade sorteia a troca de cada criatura (o objeto e o parceiro) e
// quem é jogador para o GetPlayer; TradeAccepted fica 1 (a oferta nova o zera).
func (w *tqWorld) randomTrade(r *rand.Rand, c *creature.Creature) {
	for _, q := range w.registered {
		t := [2]uint32{}
		if r.IntN(3) == 0 {
			t[0] = uint32(w.tradeObject(r, c))
			t[1] = []uint32{c.ID, c.ID, w.registered[r.IntN(len(w.registered))].ID}[r.IntN(3)]
		}
		if q == c && r.IntN(4) != 0 {
			t = [2]uint32{}
		}
		w.trade[q] = t
		w.write(w.addr[q]+tpTrade, append(append(le32(int32(t[0])), le32(int32(t[1]))...), 1))
		w.players[q.ID] = r.IntN(6) != 0
	}
}

// tradeObject sorteia um objeto para a troca: uma moeda (às vezes numa
// bolsa), a bolsa, um objeto perto ou um que não existe.
func (w *tqWorld) tradeObject(r *rand.Rand, c *creature.Creature) world.Object {
	switch r.IntN(5) {
	case 0, 1:
		return w.coins[r.IntN(len(w.coins))]
	case 2:
		return w.bags[r.IntN(len(w.bags))]
	}
	return w.randomObject(r, c)
}

// compareTrade confere a troca na memória de cada criatura.
func (w *tqWorld) compareTrade(where string) {
	for _, q := range w.registered {
		b, err := w.emu.Read(w.addr[q]+tpTrade, 9)
		if err != nil {
			w.t.Fatal(err)
		}
		t := w.trade[q]
		got := [2]uint32{binary.LittleEndian.Uint32(b), binary.LittleEndian.Uint32(b[4:])}
		if got != t {
			w.t.Fatalf("%s: troca de %s Go %v, original %v", where, q.Name, t, got)
		}
		if t != [2]uint32{} && b[8] != 0 && w.tradeSet[q] {
			w.t.Fatalf("%s: TradeAccepted de %s não foi zerado", where, q.Name)
		}
	}
}

// randomBody sorteia o corpo de c para o Move: os containers das posições
// (o objeto de c, ou NONE) e dos containers abertos (bolsas), e o que está
// em cada posição (nada, uma bolsa, uma moeda, um objeto).
func (w *tqWorld) randomBody(r *rand.Rand, c *creature.Creature) {
	for p := int32(1); p <= 10; p++ {
		k := fmt.Sprintf("%d:%d", c.ID, p)
		w.bodyCon[k] = c.Object
		if r.IntN(8) == 0 {
			w.bodyCon[k] = world.None
		}
		switch r.IntN(6) {
		case 0, 1:
			w.body[k] = world.None
		case 2:
			w.body[k] = w.bags[r.IntN(len(w.bags))]
		case 3:
			w.body[k] = w.coins[r.IntN(len(w.coins))]
		default:
			w.body[k] = w.objs[r.IntN(len(w.objs))]
		}
	}
	for p := int32(64); p <= 66; p++ {
		k := fmt.Sprintf("%d:%d", c.ID, p)
		w.bodyCon[k] = world.None
		if r.IntN(4) != 0 {
			w.bodyCon[k] = w.bags[r.IntN(len(w.bags))]
		}
	}
	seq := func(n int, codes ...int32) []int32 {
		q := make([]int32, n)
		for i := range q {
			q[i] = codes[r.IntN(len(codes))]
		}
		return q
	}
	w.invSeq = seq(10, 0, 4, 4, 4, 4, 14)
	w.conSeq = seq(10, 0, 4, 4)
	w.mergeSeq = seq(1, 0, 0, 8, 4)
	w.moveSeq = append(seq(1, 0, 0, 4, 14, 15, 16, 1, 8), seq(2, 0, 0, 0, 4)...)
}

// moveArgs sorteia o destino de um Move: um campo perto (às vezes com
// gancho), o inventário (uma posição do corpo, 0, um container aberto, um
// código inválido) e a quantidade.
func (w *tqWorld) moveArgs(r *rand.Rand, c *creature.Creature) (world.Object, int32, int32, int32, uint8) {
	obj := w.randomObject(r, c)
	switch r.IntN(8) {
	case 0:
		obj = c.Object
	case 1:
		obj = w.pictures[r.IntN(len(w.pictures))]
	case 2, 3:
		obj = w.coins[r.IntN(len(w.coins))]
	}
	count := []uint8{0, 1, 5, 50, 100, 200}[r.IntN(6)]
	if len(w.hooks) > 0 && r.IntN(4) == 0 { // um quadro num gancho, de perto ou de longe
		h := w.hooks[r.IntN(len(w.hooks))]
		if r.IntN(2) == 0 {
			c.Position.X, c.Position.Y = h[0]+r.Int32N(3)-1, h[1]+r.Int32N(3)-1
			w.fields(c)
		}
		return w.pictures[r.IntN(len(w.pictures))], h[0], h[1], 7, count
	}
	if r.IntN(2) == 0 {
		d := []int32{1, 1, 3, 9}[r.IntN(4)]
		return obj, c.Position.X + r.Int32N(2*d+1) - d, c.Position.Y + r.Int32N(2*d+1) - d, 7, count
	}
	y := []int32{0, 0, 0, 1, 3, 5, 6, 10, 64, 65, 66, 11, 63, 80, -1}[r.IntN(15)]
	z := []int32{0, 1, 2, 254, 255, -1}[r.IntN(6)]
	if y >= 64 && c.Type == creature.TypePlayer && z < 254 { // as janelas do TPlayer, que as criaturas do teste não têm
		z = 255
	}
	return obj, inventoryCode, y, z, count
}

const inventoryCode = 0xffff

// randomObject sorteia um objeto para as ações: perto de c (um do campo),
// um objeto de criatura, NONE ou um que não existe.
func (w *tqWorld) randomObject(r *rand.Rand, c *creature.Creature) world.Object {
	switch r.IntN(8) {
	case 0:
		return world.None
	case 1:
		return world.Object(9999999)
	case 2:
		f := w.crFields[r.IntN(len(w.crFields))]
		return w.st.FirstObjectOfType(f[0], f[1], 7, w.cat.Type(item.CreatureContainer))
	}
	d := []int32{1, 1, 2, 9}[r.IntN(4)]
	x, y := c.Position.X+r.Int32N(2*d+1)-d, c.Position.Y+r.Int32N(2*d+1)-d
	obj := w.st.FirstObject(x, y, 7)
	for n := r.IntN(3); n > 0 && obj != world.None && w.st.Next(obj) != world.None; n-- {
		obj = w.st.Next(obj)
	}
	return obj
}

// execEntry sorteia uma ação para Execute, com o que cada tipo lê.
func (w *tqWorld) execEntry(r *rand.Rand, c *creature.Creature) creature.ToDoEntry {
	e := w.randomEntry(r)
	p := c.Position
	switch e.Code {
	case creature.TDGo:
		d := []int32{1, 1, 1, 2}[r.IntN(4)]
		e.Data[0], e.Data[1], e.Data[2] = uint32(p.X+r.Int32N(2*d+1)-d), uint32(p.Y+r.Int32N(2*d+1)-d), uint32(p.Z)
		if r.IntN(8) == 0 {
			e.Data[2] = uint32([]int32{6, 8}[r.IntN(2)])
		}
	case creature.TDRotate:
		e.Data[0] = r.Uint32N(6) | r.Uint32N(2)<<8
	case creature.TDMove:
		obj, x, y, z, count := w.moveArgs(r, c)
		e.Data[0], e.Data[1], e.Data[2], e.Data[3], e.Data[4] = uint32(obj), uint32(x), uint32(y), uint32(z), uint32(count)
	case creature.TDTrade:
		e.Data[0], e.Data[1] = uint32(w.tradeObject(r, c)), w.registered[r.IntN(len(w.registered))].ID
		if r.IntN(6) == 0 {
			e.Data[1] = c.ID
		}
	case creature.TDUse:
		e.Data[0], e.Data[1], e.Data[2] = uint32(w.randomObject(r, c)), uint32(world.None), r.Uint32N(300)
		if r.IntN(2) == 0 {
			e.Data[1] = uint32(w.randomObject(r, c))
		}
		if e.Data[0] == uint32(world.None) && r.IntN(2) == 0 {
			e.Data[0] = uint32(w.randomObject(r, c))
		}
	case creature.TDTurn:
		e.Data[0] = uint32(w.randomObject(r, c))
	case creature.TDTalk:
		switch r.IntN(6) {
		case 0:
			e.Data[0] = 0
		case 1:
			e.Data[0] = 999999 // um número que não está na tabela
		}
		e.Data[1] = r.Uint32N(12)
	case creature.TDChangeState:
		e.Data[0] = r.Uint32N(6)
	}
	return e
}

// randomDrunk sorteia a bebedeira de c (o skill 20: Act e o temporizador).
func (w *tqWorld) randomDrunk(r *rand.Rand, c *creature.Creature) {
	s := c.Skills.Skills[20]
	s.Act, s.Cycle = 0, 0
	if r.IntN(3) == 0 {
		s.Act, s.Cycle = []int32{0, 0, 0, 1}[r.IntN(4)], []int32{1, 3, 5, 6, 6, 8}[r.IntN(6)]
	}
	w.write(w.skAddr[s]+20, le32(s.Act))
	w.write(w.skAddr[s]+52, le32(s.Cycle))
}

// randomOps sorteia os resultados das operações.
func (w *tqWorld) randomOps(r *rand.Rand) {
	code := func() []int32 {
		return []int32{[]int32{0, 0, 0, 0, 0, 49, 52, 48, 50, 1, -1}[r.IntN(11)], []int32{0, 0, 49}[r.IntN(3)]}
	}
	w.useSeq, w.turnSeq, w.talkSeq = code(), code(), code()
	w.moveSeq = code()
	w.pushAt()
}

// O ToDoGo e o MovePossible de verdade (o da base, que as criaturas do
// teste têm).
func (w *tqWorld) ToDoGo(c *creature.Creature, x, y, z int32, dest bool, maxSteps int32) result.Result {
	return w.reg.ToDoGo(c, x, y, z, dest, maxSteps, w)
}
func (w *tqWorld) MovePossible(c *creature.Creature, x, y, z int32, execute, jump bool) (bool, result.Result) {
	return w.movePossibleBool(c, x, y, z, execute, jump), result.NoError
}

func (w *tqWorld) movePossibleBool(c *creature.Creature, x, y, z int32, execute, jump bool) bool {
	return c.MovePossible(w.st, w.info.JumpPossible, x, y, z, execute, jump)
}

// Os objetos do cliente (info.c, de verdade dos dois lados).
// No corpo, GetObject usa o GetBodyObject, que no mundo do combate é stub
// (os objetos de w.body); aqui, o mesmo.
func (w *tqWorld) GetObject(id uint32, x, y, z, rnum int32, t item.ObjectType) world.Object {
	if x == 0xffff && y >= 1 && y <= 10 {
		obj := w.body[fmt.Sprintf("%d:%d", id, y)]
		if obj == world.None || t.ID() != 0 && w.st.Type(obj).ID() != t.ID() {
			return world.None
		}
		return obj
	}
	return w.info.Object(id, x, y, z, rnum, t)
}
func (w *tqWorld) ObjectInRange(id uint32, obj world.Object, rng int32) bool {
	return w.info.InRange(id, obj, rng)
}

// clientObject sorteia o código de um objeto do cliente: um campo com algo
// (o de cima, ou o primeiro de um tipo), o corpo (que não chega a ele) ou
// nada. Devolve x, y, z, rnum e o tipo.
func (w *tqWorld) clientObject(r *rand.Rand, c *creature.Creature) (int32, int32, int32, int32, int32) {
	switch r.IntN(14) {
	case 10, 11, 12, 13: // no corpo (o que o stub de GetBodyObject dá), ou um campo com criatura
		if r.IntN(2) == 0 {
			y := 1 + r.Int32N(10)
			tp := int32(0)
			if obj := w.body[fmt.Sprintf("%d:%d", c.ID, y)]; obj != world.None && r.IntN(2) == 0 {
				tp = w.st.Type(obj).ID()
			}
			return 0xffff, y, 0, 0, tp
		}
		f := w.crFields[r.IntN(len(w.crFields))]
		if r.IntN(2) == 0 { // o primeiro objeto de criatura do campo
			return f[0], f[1], 7, 0, item.CreatureContainer
		}
		return f[0], f[1], 7, -1, []int32{0, item.CreatureContainer}[r.IntN(2)]
	case 0: // nada, um código inválido, ou uma janela de quem não é jogador (as criaturas
		// do teste não têm o TPlayer, com as janelas)
		y := []int32{0, 20, 64}[r.IntN(3)]
		if y == 64 && c.Type == creature.TypePlayer {
			y = 20
		}
		return 0xffff, y, 0, 0, 0
	case 1:
		return c.Position.X + r.Int32N(5) - 2, c.Position.Y + r.Int32N(5) - 2, 7, -1, 0
	}
	x, y := 32001+r.Int32N(18), 32001+r.Int32N(18)
	if r.IntN(2) == 0 {
		x, y = c.Position.X+r.Int32N(3)-1, c.Position.Y+r.Int32N(3)-1
	}
	obj := w.st.FirstObject(x, y, 7)
	n := r.IntN(3)
	for ; n > 0 && obj != world.None && w.st.Next(obj) != world.None; n-- {
		obj = w.st.Next(obj)
	}
	tp := int32(0)
	if obj != world.None {
		tp = w.st.Type(obj).ID()
	}
	if r.IntN(3) == 0 {
		return x, y, []int32{7, 7, 6, 8}[r.IntN(4)], -1, []int32{0, tp}[r.IntN(2)]
	}
	return x, y, 7, int32(r.IntN(3)), tp
}

// vec devolve o primeiro índice, o espaço e os dados do vector de c (o
// header: +0 e +4 os índices já tocados, +8 o primeiro, +0xc o espaço,
// +0x10 o bloco, +0x14 se tem valor inicial, +0x18 ele, +0x30 os dados).
func (w *tqWorld) vec(c *creature.Creature) (start, space int32, data uint32) {
	h := w.addr[c] + tcToDoList
	return int32(w.u32(h + 8)), int32(w.u32(h + 0xc)), w.u32(h + 0x30)
}

func (w *tqWorld) entryAddr(c *creature.Creature, i int32) uint32 {
	start, _, data := w.vec(c)
	return data + uint32(i-start)*toDoSize
}

func toDoBytes(e creature.ToDoEntry) []byte {
	b := le32(int32(e.Code))
	for _, v := range e.Data {
		b = append(b, le32(int32(v))...)
	}
	return b
}

// addText guarda s nas duas tabelas de strings.
func (w *tqWorld) addText(s string) uint32 {
	o := call(w.t, w.emu, "_Z16AddDynamicStringPc", emuclient.Str(s))
	if n := w.st.AddText(s); n != o.EAX {
		w.t.Fatalf("AddDynamicString: Go %d, original %d", n, o.EAX)
	}
	w.same("AddDynamicString", o)
	return o.EAX
}

// randomEntry sorteia uma ação, com os campos do tipo dela.
func (w *tqWorld) randomEntry(r *rand.Rand) creature.ToDoEntry {
	e := creature.ToDoEntry{Code: creature.ToDoType(r.IntN(10))}
	for i := range e.Data {
		e.Data[i] = r.Uint32N(5)
	}
	switch e.Code {
	case creature.TDWait:
		e.Data[0] = w.ms - 100 + r.Uint32N(400)
	case creature.TDGo:
		e.Data[0], e.Data[1], e.Data[2] = 32000+r.Uint32N(10), 32000+r.Uint32N(10), 7
	case creature.TDTalk:
		e.Data[0] = w.addText(fmt.Sprintf("fala %d", r.IntN(100)))
		e.Data[2] = 0
		if r.IntN(2) == 0 {
			e.Data[2] = w.addText("Ana")
		}
		e.Data[3] = uint32(r.IntN(2))
	}
	return e
}

// randomToDo sorteia a fila de c (até o último índice tocado do vector:
// os outros o original não guarda quando cresce) e os tempos.
func (w *tqWorld) randomToDo(r *rand.Rand, c *creature.Creature) {
	space := int32(w.u32(w.addr[c]+tcToDoList+4)) + 1
	if space <= 0 {
		w.t.Fatalf("vector de %s sem espaço (%d)", c.Name, space)
	}
	c.ToDoList = make([]creature.ToDoEntry, space)
	for i := int32(0); i < space; i++ {
		c.ToDoList[i] = creature.ToDoEntry{Code: creature.ToDoType(r.IntN(10)), Data: [5]uint32{r.Uint32N(9), r.Uint32N(2)}}
	}
	c.NrToDo = r.Int32N(min(space, 6) + 1)
	if r.IntN(5) == 0 { // a fila cheia: a próxima ação faz o vector crescer
		c.NrToDo = space
	}
	for i := int32(0); i < c.NrToDo; i++ {
		c.ToDoList[i] = w.randomEntry(r)
	}
	c.ActToDo = r.Int32N(c.NrToDo + 1)
	if c.ActToDo == space { // a posição nova do vector não tem valor inicial: lixo no original
		c.ActToDo--
	}
	c.LockToDo, c.Stop = r.IntN(2) == 0, r.IntN(4) == 0
	for i := int32(0); i < space; i++ {
		w.write(w.entryAddr(c, i), toDoBytes(c.ToDoList[i]))
	}
	near := func() uint32 { return w.ms - 300 + r.Uint32N(900) }
	c.EarliestWalkTime, c.EarliestMultiuseTime, c.EarliestSpellTime = near(), near(), near()
	c.EarliestAttackTime = near()
	w.writeCombat(c)
	w.fields(c)
}

// compareToDo confere a fila de c: o que cada tipo usa das ações em uso.
func (w *tqWorld) compareToDo(where string, c *creature.Creature) {
	w.t.Helper()
	for i := int32(0); i < c.NrToDo; i++ {
		a := w.entryAddr(c, i)
		code := creature.ToDoType(w.u32(a))
		var got [5]uint32
		for k := range got {
			got[k] = w.u32(a + 4 + uint32(4*k))
		}
		e := c.ToDoList[i]
		n := map[creature.ToDoType]int{creature.TDWait: 1, creature.TDGo: 3, creature.TDRotate: 1, creature.TDTalk: 3,
			creature.TDChangeState: 1, creature.TDAttack: 0, creature.TDUse: 3, creature.TDTurn: 1, creature.TDTrade: 2,
			creature.TDMove: 5}
		k, ok := n[e.Code]
		if !ok {
			k = 5
		}
		want := e.Data
		if e.Code == creature.TDTalk && byte(got[3]) != byte(want[3]) {
			w.t.Fatalf("%s: ToDoList[%d] CheckSpamming Go %d, original %d", where, i, want[3], byte(got[3]))
		}
		if code != e.Code || fmt.Sprint(got[:k]) != fmt.Sprint(want[:k]) {
			w.t.Fatalf("%s: ToDoList[%d] Go %d %v, original %d %v", where, i, e.Code, want[:k], code, got[:k])
		}
	}
}

func (w *tqWorld) tdStep(r *rand.Rand, where string) {
	t := w.t
	c := w.registered[r.IntN(len(w.registered))]
	tg := w.registered[r.IntN(len(w.registered))]
	w.randomAttack(r, c, tg)
	w.randomToDo(r, c)
	a := w.addr[c]
	var o emuclient.Result
	res, ret, hasRet := result.NoError, uint32(0), false
	after := func() {}
	w.tradeSet = map[*creature.Creature]bool{}
	restore := func() {}
	defer func() { w.lastOps = append(w.lastOps, where)[max(0, len(w.lastOps)-5):] }()
	switch r.IntN(41) {
	case 0:
		where += " ToDoClear()"
		o = call(t, w.emu, "_ZN9TCreature9ToDoClearEv", a)
		ret, hasRet = uint32(b01(w.reg.ToDoClear(c, w))), true
		o.EAX &= 0xff
	case 1:
		where += " ToDoStop()"
		o = call(t, w.emu, "_ZN9TCreature8ToDoStopEv", a)
		w.reg.ToDoStop(c, w)
	case 2:
		e := w.randomEntry(r)
		where += fmt.Sprintf(" ToDoAdd(%v)", e)
		o = call(t, w.emu, "_ZN9TCreature7ToDoAddER10TToDoEntry", a, emuclient.Bytes(toDoBytes(e)))
		w.reg.ToDoAdd(c, e, w)
	case 3:
		where += " ToDoStart()"
		o = call(t, w.emu, "_ZN9TCreature9ToDoStartEv", a)
		w.reg.ToDoStart(c, w)
	case 4:
		where += " ToDoYield()"
		o = call(t, w.emu, "_ZN9TCreature9ToDoYieldEv", a)
		w.reg.ToDoYield(c, w)
	case 5:
		ms := r.Int32N(600) - 100
		where += fmt.Sprintf(" ToDoWait(%d)", ms)
		o = call(t, w.emu, "_ZN9TCreature8ToDoWaitEi", a, ms)
		w.reg.ToDoWait(c, ms, w)
	case 6:
		mode := r.Int32N(10)
		text := []string{"oi", "", "hi there"}[r.IntN(3)]
		var to *string
		args := []any{a, mode, int32(0), emuclient.Str(text), int32(r.IntN(2))}
		if r.IntN(2) == 0 {
			s := []string{"Bob", ""}[r.IntN(2)]
			to, args[2] = &s, emuclient.Str(s)
		}
		where += fmt.Sprintf(" ToDoTalk(%d, %v, %q)", mode, to != nil, text)
		o = call(t, w.emu, "_ZN9TCreature8ToDoTalkEiPcS0_b", args...)
		w.reg.ToDoTalk(c, mode, to, &text, args[4] == int32(1), w)
	case 7:
		s := r.Int32N(6)
		where += fmt.Sprintf(" ToDoChangeState(%d)", s)
		o = call(t, w.emu, "_ZN9TCreature15ToDoChangeStateEi", a, s)
		w.reg.ToDoChangeState(c, s, w)
	case 8:
		d := r.Int32N(7) - 1
		where += fmt.Sprintf(" ToDoRotate(%d)", d)
		o = call(t, w.emu, "_ZN9TCreature10ToDoRotateEi", a, d)
		res = w.reg.ToDoRotate(c, d, w)
	case 11, 12, 13:
		c.Position.X, c.Position.Y, c.Position.Z = 32006+r.Int32N(9), 32006+r.Int32N(9), 7
		w.fields(c)
		x, y, z := c.Position.X+r.Int32N(21)-10, c.Position.Y+r.Int32N(21)-10, c.Position.Z
		switch r.IntN(8) {
		case 0, 1: // perto
			x, y = c.Position.X+r.Int32N(3)-1, c.Position.Y+r.Int32N(3)-1
		case 2: // na beira do quadrado
			vis := []int32{7, 10}[b01(c.Type != creature.TypePlayer)]
			x, y = c.Position.X+[]int32{-vis, vis}[r.IntN(2)], c.Position.Y+r.Int32N(2*vis+1)-vis
		case 3: // outro andar
			z = []int32{6, 7, 8}[r.IntN(3)]
		}
		if c.NrToDo > 0 && r.IntN(3) == 0 { // o destino do último passo
			if e := c.ToDoList[c.NrToDo-1]; e.Code == creature.TDGo {
				x, y, z = int32(e.Data[0]), int32(e.Data[1]), int32(e.Data[2])
			}
		}
		dest, steps := r.IntN(2) == 0, []int32{1, 3, 100, 0}[r.IntN(4)]
		where += fmt.Sprintf(" ToDoGo(%d,%d,%d,%v,%d)", x, y, z, dest, steps)
		o = call(t, w.emu, "_ZN9TCreature6ToDoGoEiiibi", a, x, y, z, b01(dest), steps)
		res = w.reg.ToDoGo(c, x, y, z, dest, steps, w)
	case 14, 15: // o TShortway direto, com o quadrado e a criatura que o ToDoGo nunca dá
		vx, vy := []int32{7, 3, 1, 0, -1, 101, 100}[r.IntN(7)], []int32{7, 2, 0, 101}[r.IntN(4)]
		var cr any = a
		var gc *creature.Creature = c
		if r.IntN(6) == 0 {
			cr, gc = int32(0), nil
		}
		c.Position.X, c.Position.Y, c.Position.Z = 32006+r.Int32N(9), 32006+r.Int32N(9), 7
		w.fields(c)
		x, y := c.Position.X+r.Int32N(9)-4, c.Position.Y+r.Int32N(9)-4
		dest, steps := r.IntN(2) == 0, []int32{1, 3, 100}[r.IntN(3)]
		where += fmt.Sprintf(" TShortway(%d,%d).Calculate(%d,%d,%v,%d)", vx, vy, x, y, dest, steps)
		buf, err := w.emu.Alloc(0x24, nil)
		if err != nil {
			t.Fatal(err)
		}
		sw := w.reg.NewShortway(gc, vx, vy, w)
		ctor, dtor := []string{"_ZN9TShortwayC1EP9TCreatureii", "_ZN9TShortwayC2EP9TCreatureii"}[r.IntN(2)], []string{"_ZN9TShortwayD1Ev", "_ZN9TShortwayD2Ev"}[r.IntN(2)]
		w.same(where+" TShortway", call(t, w.emu, ctor, buf, cr, vx, vy))
		ret, hasRet = uint32(b01(sw.Calculate(x, y, dest, steps))), true
		o = call(t, w.emu, "_ZN9TShortway9CalculateEiibi", buf, x, y, b01(dest), steps)
		o.EAX &= 0xff
		after = func() { w.same(where+" ~TShortway", call(t, w.emu, dtor, buf)) }
	case 16, 17, 18, 19, 20, 21:
		c.Position.X, c.Position.Y, c.Position.Z = 32003+r.Int32N(15), 32003+r.Int32N(15), []int32{7, 7, 7, 7, 6, 8}[r.IntN(6)]
		w.fields(c)
		x, y, z, rnum, tp := w.clientObject(r, c)
		ot := emuclient.Bytes(le32(tp))
		dx, dy, dz := c.Position.X+r.Int32N(5)-2, c.Position.Y+r.Int32N(5)-2, []int32{7, 7, 7, 6}[r.IntN(4)]
		count := uint8(r.IntN(3))
		obj := w.st.FirstObject(x, y, 7)
		switch r.IntN(5) {
		case 0:
			obj = world.Object(9999999)
		case 1:
			f := w.crFields[r.IntN(len(w.crFields))]
			obj = w.st.FirstObjectOfType(f[0], f[1], 7, w.cat.Type(item.CreatureContainer))
		}
		switch k := []int{0, 0, 0, 1, 2, 2, 2, 3, 4, 5}[r.IntN(10)]; k {
		case 0:
			where += fmt.Sprintf(" ToDoMove(%d,%d,%d,%d,%d → %d,%d,%d ×%d)", x, y, z, tp, rnum, dx, dy, dz, count)
			o = call(t, w.emu, "_ZN9TCreature8ToDoMoveEiii10ObjectTypehiiih", a, x, y, z, ot, rnum&0xff, dx, dy, dz, int32(count))
			res = w.reg.ToDoMove(c, x, y, z, w.cat.Type(tp), uint8(rnum), dx, dy, dz, count, w)
		case 1:
			where += fmt.Sprintf(" ToDoMove(%d → %d,%d,%d ×%d)", obj, dx, dy, dz, count)
			o = call(t, w.emu, "_ZN9TCreature8ToDoMoveE6Objectiiih", a, emuclient.Bytes(le32(int32(obj))), dx, dy, dz, int32(count))
			res = w.reg.ToDoMoveObject(c, obj, dx, dy, dz, count, w)
		case 2:
			if r.IntN(2) == 0 { // o objeto de cima, que se pega
				rnum, tp, ot = -1, 0, emuclient.Bytes(le32(0))
			}
			partner := []uint32{0, 0x40000999, w.registered[r.IntN(len(w.registered))].ID, w.registered[r.IntN(len(w.registered))].ID}[r.IntN(4)]
			where += fmt.Sprintf(" ToDoTrade(%d,%d,%d,%d,%d, %d)", x, y, z, tp, rnum, partner)
			o = call(t, w.emu, "_ZN9TCreature9ToDoTradeEiii10ObjectTypehm", a, x, y, z, ot, rnum&0xff, partner)
			res = w.reg.ToDoTrade(c, x, y, z, w.cat.Type(tp), uint8(rnum), partner, w)
		case 3:
			x2, y2, z2, rnum2, tp2 := w.clientObject(r, c)
			extra := uint8(r.IntN(4))
			where += fmt.Sprintf(" ToDoUse(%d, %d,%d,%d,%d,%d, %d, %d,%d,%d,%d,%d)", count, x, y, z, tp, rnum, extra, x2, y2, z2, tp2, rnum2)
			o = call(t, w.emu, "_ZN9TCreature7ToDoUseEhiii10ObjectTypehhiiiS0_h", a, int32(count), x, y, z, ot, rnum&0xff,
				int32(extra), x2, y2, z2, emuclient.Bytes(le32(tp2)), rnum2&0xff)
			res = w.reg.ToDoUse(c, count, x, y, z, w.cat.Type(tp), uint8(rnum), extra, x2, y2, z2, w.cat.Type(tp2), uint8(rnum2), w)
		case 4:
			obj2 := w.st.FirstObject(dx, dy, 7)
			if r.IntN(4) == 0 {
				obj2 = world.Object(9999998)
			}
			where += fmt.Sprintf(" ToDoUse(%d, %d, %d)", count, obj, obj2)
			o = call(t, w.emu, "_ZN9TCreature7ToDoUseEh6ObjectS0_", a, int32(count), emuclient.Bytes(le32(int32(obj))),
				emuclient.Bytes(le32(int32(obj2))))
			res = w.reg.ToDoUseObjects(c, count, obj, obj2, w)
		default:
			where += fmt.Sprintf(" ToDoTurn(%d,%d,%d,%d,%d)", x, y, z, tp, rnum)
			o = call(t, w.emu, "_ZN9TCreature8ToDoTurnEiii10ObjectTypeh", a, x, y, z, ot, rnum&0xff)
			res = w.reg.ToDoTurn(c, x, y, z, w.cat.Type(tp), uint8(rnum), w)
		}
	case 22, 23, 24, 25, 26: // a execução, com uma fila sorteada para ela
		c.Position.X, c.Position.Y, c.Position.Z = 32004+r.Int32N(13), 32004+r.Int32N(13), 7
		for i := int32(0); i < c.NrToDo; i++ {
			c.ToDoList[i] = w.execEntry(r, c)
			w.write(w.entryAddr(c, i), toDoBytes(c.ToDoList[i]))
		}
		c.LockToDo = r.IntN(8) != 0
		c.IsDead = r.IntN(12) == 0
		c.NextWakeup = w.ms - 200 + r.Uint32N(240)
		w.fields(c)
		w.randomDrunk(r, c)
		w.randomTrade(r, c)
		w.randomBody(r, c)
		w.randomOps(r)
		where += fmt.Sprintf(" Execute() fila %v ativa %d de %d", c.ToDoList[:c.NrToDo], c.ActToDo, c.NrToDo)
		o = call(t, w.emu, "_ZN9TCreature7ExecuteEv", a)
		w.reg.Execute(c, w.races, w)
	case 27: // um passo direto
		c.Position.X, c.Position.Y, c.Position.Z = 32004+r.Int32N(13), 32004+r.Int32N(13), 7
		w.fields(c)
		w.randomDrunk(r, c)
		w.randomOps(r)
		x, y, z := c.Position.X+r.Int32N(5)-2, c.Position.Y+r.Int32N(5)-2, []int32{7, 7, 7, 7, 6, 8}[r.IntN(6)]
		where += fmt.Sprintf(" Go(%d,%d,%d) de %v", x, y, z, c.Position)
		o = call(t, w.emu, "_ZN9TCreature2GoEiii", a, x, y, z)
		res = w.reg.Go(c, x, y, z, w)
	case 28: // os giros
		switch r.IntN(3) {
		case 0:
			d := r.Int32N(300)
			where += fmt.Sprintf(" Rotate(%d)", d)
			o = call(t, w.emu, "_ZN9TCreature6RotateEh", a, d)
			w.reg.Rotate(c, uint8(d), w)
		default:
			tg.Position.X, tg.Position.Y = c.Position.X+r.Int32N(7)-3, c.Position.Y+r.Int32N(7)-3
			w.fields(tg)
			var ta any = w.addr[tg]
			gt := tg
			if r.IntN(8) == 0 {
				ta, gt = int32(0), nil
			}
			where += fmt.Sprintf(" Rotate(%v → %v)", c.Position, tg.Position)
			o = call(t, w.emu, "_ZN9TCreature6RotateEPS_", a, ta)
			w.reg.RotateTo(c, gt, w)
		}
	case 29: // usar e girar direto
		c.Position.X, c.Position.Y, c.Position.Z = 32004+r.Int32N(13), 32004+r.Int32N(13), 7
		w.fields(c)
		w.randomOps(r)
		obj, obj2 := w.randomObject(r, c), w.randomObject(r, c)
		if r.IntN(3) == 0 {
			obj2 = world.None
		}
		if r.IntN(4) == 0 {
			where += fmt.Sprintf(" Turn(%d)", obj)
			o = call(t, w.emu, "_ZN9TCreature4TurnE6Object", a, emuclient.Bytes(le32(int32(obj))))
			res = w.reg.Turn(c, obj, w)
			break
		}
		extra := uint8(r.IntN(4))
		where += fmt.Sprintf(" Use(%d, %d, %d)", obj, obj2, extra)
		o = call(t, w.emu, "_ZN9TCreature3UseE6ObjectS0_h", a, emuclient.Bytes(le32(int32(obj))),
			emuclient.Bytes(le32(int32(obj2))), int32(extra))
		res = w.reg.Use(c, obj, obj2, extra, w)
	case 30, 31: // mover direto
		c.Position.X, c.Position.Y, c.Position.Z = 32004+r.Int32N(13), 32004+r.Int32N(13), 7
		w.fields(c)
		w.randomDrunk(r, c)
		w.randomOps(r)
		w.randomBody(r, c)
		w.pushAt()
		obj, x, y, z, count := w.moveArgs(r, c)
		if x == inventoryCode && y >= 1 && y <= 10 && w.st.Exists(obj) && w.st.Type(obj).ID() == 269 && r.IntN(2) == 0 {
			w.body[fmt.Sprintf("%d:%d", c.ID, y)] = w.coins[r.IntN(len(w.coins))] // a pilha para juntar
			w.pushAt()
		}
		where += fmt.Sprintf(" Move(%d, %d,%d,%d ×%d) de %v", obj, x, y, z, count, c.Position)
		o = call(t, w.emu, "_ZN9TCreature4MoveE6Objectiiih", a, emuclient.Bytes(le32(int32(obj))), x, y, z, int32(count))
		res = w.reg.Move(c, obj, x, y, z, count, w)
	case 32: // trocar direto: quase sempre entre jogadores, com o objeto e o parceiro perto
		var pl []*creature.Creature
		for _, q := range w.registered {
			if q.Type == creature.TypePlayer {
				pl = append(pl, q)
			}
		}
		if len(pl) > 0 && r.IntN(6) != 0 {
			c = pl[r.IntN(len(pl))]
			a = w.addr[c]
			w.randomToDo(r, c)
			if len(pl) > 1 {
				for tg = c; tg == c; {
					tg = pl[r.IntN(len(pl))]
				}
			}
		}
		c.Position.X, c.Position.Y, c.Position.Z = 32004+r.Int32N(13), 32004+r.Int32N(13), 7
		obj := w.tradeObject(r, c)
		if w.st.Exists(obj) && r.IntN(5) != 0 {
			x, y, _ := w.ObjectCoordinates(obj)
			c.Position.X, c.Position.Y = x+r.Int32N(3)-1, y+r.Int32N(3)-1
		}
		w.fields(c)
		if r.IntN(4) != 0 && tg != c { // o parceiro perto
			tg.Position.X, tg.Position.Y, tg.Position.Z = c.Position.X+r.Int32N(5)-2, c.Position.Y+r.Int32N(5)-2, 7
			w.fields(tg)
		}
		w.randomTrade(r, c)
		w.players[tg.ID] = r.IntN(8) != 0
		w.pushAt()
		partner := []uint32{tg.ID, tg.ID, tg.ID, c.ID, 0x40000999}[r.IntN(5)]
		if t := w.trade[tg]; r.IntN(3) == 0 { // o parceiro já oferece algo a c
			if t[0] == 0 {
				t[0] = uint32(w.tradeObject(r, c))
			}
			t[1] = c.ID
			w.trade[tg] = t
			w.write(w.addr[tg]+tpTrade, append(le32(int32(t[0])), le32(int32(t[1]))...))
		}
		where += fmt.Sprintf(" Trade(%d, %d) troca %v parceiro %v", obj, partner, w.trade[c], w.trade[tg])
		o = call(t, w.emu, "_ZN9TCreature5TradeE6Objectm", a, emuclient.Bytes(le32(int32(obj))), partner)
		res = w.reg.Trade(c, obj, partner, w)
	case 33: // pôr no mapa
		c.Position.X, c.Position.Y, c.Position.Z = 32002+r.Int32N(17), 32002+r.Int32N(17), []int32{7, 7, 7, 6}[r.IntN(4)]
		c.Start = world.Point{X: 32000 + r.Int32N(21), Y: 32000 + r.Int32N(21), Z: 7}
		if r.IntN(5) == 0 {
			c.Start.Z = 6 // sem setor: sem container
		}
		w.fields(c)
		w.isHouse = map[string]bool{fmt.Sprintf("%d,%d,%d", c.Position.X, c.Position.Y, c.Position.Z): r.IntN(2) == 0}
		w.exitPos = map[uint16][3]int32{}
		if r.IntN(2) == 0 {
			w.exitPos[0] = [3]int32{32000 + r.Int32N(21), 32000 + r.Int32N(21), []int32{7, 6}[r.IntN(2)]}
		}
		w.createSeq = []int32{[]int32{0, 0, 4, 1}[r.IntN(4)]}
		w.pushAt()
		where += fmt.Sprintf(" SetOnMap() em %v início %v", c.Position, c.Start)
		o = call(t, w.emu, "_ZN9TCreature8SetOnMapEv", a)
		ret, hasRet = uint32(b01(w.reg.SetOnMap(c, w))), true
		o.EAX &= 0xff
		old := c.Object
		restore = func() { c.Object = old; w.fields(c) }
	case 34: // tirar do mapa
		old := c.Object
		if r.IntN(5) == 0 {
			c.Object = world.None
			w.fields(c)
		}
		w.deleteSeq = []int32{[]int32{0, 0, 31, 1}[r.IntN(4)]}
		w.pushAt()
		where += fmt.Sprintf(" DelOnMap() de %d", c.Object)
		o = call(t, w.emu, "_ZN9TCreature8DelOnMapEv", a)
		ret, hasRet = uint32(b01(w.reg.DelOnMap(c, w))), true
		o.EAX &= 0xff
		restore = func() { c.Object = old; w.fields(c) }
	case 35, 36: // andou: a posição antes do passo, longe ou perto do objeto
		ox, oy, oz := int32(32008), int32(32008), int32(7)
		if w.st.Exists(c.Object) {
			ox, oy, oz = w.ObjectCoordinates(c.Object)
		}
		d := []int32{1, 1, 1, 2, 9}[r.IntN(5)]
		c.Position.X, c.Position.Y = ox+r.Int32N(2*d+1)-d, oy+r.Int32N(2*d+1)-d
		c.Position.Z = oz + []int32{0, 0, 0, 0, 1, -1, 2}[r.IntN(7)]
		c.Connected = w.conn[c] != 0
		w.fields(c)
		w.resetChains() // com a posição de antes do passo
		w.randomTrade(r, c)
		if c.Type == creature.TypePlayer && r.IntN(2) == 0 { // uma troca em curso: o objeto (às vezes sumido) e o parceiro
			t := [2]uint32{uint32(w.tradeObject(r, c)), tg.ID}
			if r.IntN(4) == 0 {
				t[0] = 9999999
			}
			w.trade[c] = t
			w.write(w.addr[c]+tpTrade, append(le32(int32(t[0])), le32(int32(t[1]))...))
			tg.Position.X, tg.Position.Y, tg.Position.Z = ox+r.Int32N(5)-2, oy+r.Int32N(5)-2, 7
			w.fields(tg)
		}
		w.openCon = map[string]world.Object{}
		for i := int32(0); i < 16; i++ {
			if r.IntN(4) == 0 {
				w.openCon[fmt.Sprintf("%d:%d", a, i)] = []world.Object{w.bags[r.IntN(len(w.bags))],
					w.coins[r.IntN(len(w.coins))], world.Object(9999999)}[r.IntN(3)]
			}
		}
		w.setBeat([]int32{50, 50, 100, 1}[r.IntN(4)])
		w.pushAt()
		where += fmt.Sprintf(" NotifyGo() de %v para %d,%d,%d", c.Position, ox, oy, oz)
		o = call(t, w.emu, "_ZN9TCreature8NotifyGoEv", a)
		w.reg.NotifyGo(c, w)
	case 37: // girou para um objeto
		obj := w.randomObject(r, c)
		where += fmt.Sprintf(" NotifyTurn(%d)", obj)
		o = call(t, w.emu, "_ZN9TCreature10NotifyTurnE6Object", a, emuclient.Bytes(le32(int32(obj))))
		w.reg.NotifyTurn(c, obj, w)
	case 38: // sumiu (e volta à cadeia depois) ou apareceu (fora da cadeia antes)
		w.resetChains()
		c.Connected = w.conn[c] != 0
		c.LoggingOut = false
		w.fields(c)
		if r.IntN(2) == 0 {
			where += " NotifyDelete()"
			o = call(t, w.emu, "_ZN9TCreature12NotifyDeleteEv", a)
			w.reg.NotifyDelete(c, w)
			restore = func() { w.chain(c, true) }
			break
		}
		w.chain(c, false)
		where += " NotifyCreate()"
		o = call(t, w.emu, "_ZN9TCreature12NotifyCreateEv", a)
		w.reg.NotifyCreate(c)
	case 39: // mudou o inventário: as roupas no corpo, os bônus, a roupa e a ilusão
		for p := int32(1); p <= 10; p++ {
			k := fmt.Sprintf("%d:%d", c.ID, p)
			switch r.IntN(4) {
			case 0:
				w.body[k] = w.boosts[r.IntN(len(w.boosts))]
			case 1:
				w.body[k] = world.None
			}
		}
		for _, s := range c.Skills.Skills {
			s.DAct = []int32{0, 0, 0, 10, 1, -5}[r.IntN(6)]
			w.write(w.skAddr[s]+4, le32(s.DAct))
		}
		ill := c.Skills.Skills[16]
		ill.Cycle = []int32{0, 0, 5}[r.IntN(3)]
		w.write(w.skAddr[ill]+52, le32(ill.Cycle))
		if r.IntN(3) == 0 {
			c.Outfit = creature.Outfit{}
			c.Outfit.Colors[2] = byte(r.IntN(3))
		}
		if r.IntN(8) == 0 { // o objeto que não existe (e volta depois)
			old := c.Object
			c.Object = world.Object(9999999)
			restore = func() { c.Object = old; w.fields(c) }
		}
		c.Connected = w.conn[c] != 0
		w.fields(c)
		w.pushAt()
		where += fmt.Sprintf(" NotifyChangeInventory() roupa %v", c.Outfit)
		o = call(t, w.emu, "_ZN9TCreature21NotifyChangeInventoryEv", a)
		w.reg.NotifyChangeInventory(c, w)
		after = func() { w.compareDAct(where, c) }
	case 40: // o alvo se mexeu, no meio de um ataque
		c.AttackDest = []uint32{tg.ID, tg.ID, tg.ID, 0x40000999}[r.IntN(4)]
		c.ChaseMode = []uint8{1, 1, 1, 0}[r.IntN(4)]
		c.EarliestAttackTime = w.ms + []uint32{0, 150, 200, 201, 500, 1500, 1500, 800}[r.IntN(8)]
		c.LockToDo, c.IsDead = r.IntN(6) != 0, r.IntN(10) == 0
		if c.NrToDo > 0 {
			c.ActToDo = r.Int32N(c.NrToDo)
			if r.IntN(4) != 0 {
				c.ToDoList[c.ActToDo] = creature.ToDoEntry{Code: creature.TDAttack}
				w.write(w.entryAddr(c, c.ActToDo), toDoBytes(c.ToDoList[c.ActToDo]))
			}
		}
		if r.IntN(4) != 0 {
			tg.Position.X, tg.Position.Y = c.Position.X+r.Int32N(9)-4, c.Position.Y+r.Int32N(9)-4
			w.fields(tg)
		}
		w.writeCombat(c)
		w.fields(c)
		w.pushAt()
		id := []uint32{c.AttackDest, c.AttackDest, c.AttackDest, c.ID, 0, tg.ID}[r.IntN(6)]
		kind := []int32{2, 2, 2, 1}[r.IntN(4)]
		where += fmt.Sprintf(" CreatureMoveStimulus(%d, %d)", id, kind)
		o = call(t, w.emu, "_ZN9TCreature20CreatureMoveStimulusEmi", a, id, kind)
		w.reg.CreatureMoveStimulus(c, id, kind, w)
	case 9:
		where += " ToDoAttack()"
		o = call(t, w.emu, "_ZN9TCreature10ToDoAttackEv", a)
		res = w.reg.ToDoAttack(c, w)
	default:
		where += " CalculateDelay()"
		o = call(t, w.emu, "_ZN9TCreature14CalculateDelayEv", a)
		ret, hasRet = uint32(w.reg.CalculateDelay(c, w)), true
	}
	if hasRet && ret != o.EAX {
		t.Fatalf("%s: Go %d, original %d", where, int32(ret), int32(o.EAX))
	}
	w.sameAt(where, res, o, c, c)
	after()
	w.compareToDo(where, c)
	w.compareQueue(where)
	w.compareTrade(where)
	restore()
	if r.IntN(4) == 0 {
		w.compareStrings(where)
	}
}

// compareStrings limpa os textos apagados nos dois lados (o apagado só é
// reaproveitado depois da limpeza) e confere o número do próximo texto.
func (w *tqWorld) compareStrings(where string) {
	for _, err := range w.strs.Cleanup() {
		w.log.Error(err.Error())
	}
	w.same(where+" CleanupDynamicStrings", call(w.t, w.emu, "_Z21CleanupDynamicStringsv"))
	o := call(w.t, w.emu, "_Z16AddDynamicStringPc", emuclient.Str("probe"))
	if n := w.st.AddText("probe"); n != o.EAX {
		w.t.Fatalf("%s: texto novo Go %d, original %d", where, n, o.EAX)
	}
	w.same(where+" AddDynamicString", o)
}

func TestToDoAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 30
	if testing.Short() {
		worlds = 3
	}
	inShards(t, 2, worlds, 391, 392, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newTQWorld(t, emu, r)
			for n := 0; n < 200; n++ {
				w.tdStep(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
