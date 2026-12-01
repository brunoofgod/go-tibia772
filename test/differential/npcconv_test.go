package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/npc"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// A conversa e o comércio dos NPCs (crnonpl.c, fatia 3a): TalkStimulus,
// IdleStimulus, CreatureMoveStimulus, DamageStimulus, MovePossible,
// GiveTo, GetFrom, GiveMoney, GetMoney, Enqueue, TurnToInterlocutor,
// ChangeState e ChangeNPCState, no mundo de reagir, com o NPC como um TNPC
// na memória do emulador (a vtable, a fila, o banco de regras), react de
// verdade, e Rotate, os ToDo, a busca de jogadores, CreateAtCreature e
// DeleteAtCreature como stubs.

const (
	ncSize     = 0x3a0
	ncVtable   = 0x08127ce8 // a vtable de TNPC (depois do offset-to-top e do typeinfo)
	ncID       = 0x208
	ncStart    = 0x264 // Start, Position
	ncRadius   = 0x288
	ncType     = 0x28c
	ncLockToDo = 0x315
	ncQueue    = 0x33c // vector<unsigned long>: os IDs
	ncTexts    = 0x35c // vector<unsigned long>: as falas
	ncQueueLen = 0x37c
	ncDB       = 0x380
	ncSelfID   = creature.FirstNonplayerID + 900
)

type ncWorld struct {
	*rcWorld
	near []uint32 // os IDs da busca de jogadores
}

func newNcWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *ncWorld {
	t.Helper()
	w := &ncWorld{rcWorld: newRcWorld(t, emu, r)}
	for _, fn := range []string{"_ZN4TNPC6GiveToE10ObjectTypei", "_ZN4TNPC8GetMoneyEi", "_ZN4TNPC7EnqueueEmPc",
		"_ZN4TNPC12MovePossibleEiiibb"} {
		if err := emu.Restore(fn); err != nil {
			t.Fatal(err)
		}
	}
	for _, fn := range []string{"_ZN9TCreature6RotateEh", "_ZN9TCreature9ToDoYieldEv", "_ZN14TFindCreaturesC1Eiimi",
		"_ZN14TFindCreatures7getNextEv", "_ZN9TCreature9ToDoClearEv", "_Z16CreateAtCreaturem10ObjectTypem",
		"_ZN9TCreature6ToDoGoEiiibi"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	// as moedas: os significados 1, 2 e 3 (os tipos empilháveis do catálogo)
	sp := make([]byte, 16)
	for m, tp := range map[int]int32{1: 244, 2: 245, 3: 269} {
		w.cat.SetSpecial(item.SpecialMeaning(m), tp)
		binary.LittleEndian.PutUint32(sp[4*m:], uint32(tp))
	}
	if err := emu.WriteGlobalBytes("SpecialObjects", sp); err != nil {
		t.Fatal(err)
	}
	// o NPC: um TNPC (a vtable, o ID, o tipo, a fila, o banco)
	a, err := emu.Alloc(ncSize, make([]byte, ncSize))
	if err != nil {
		t.Fatal(err)
	}
	c := w.n.Creature
	delete(w.addr, c)
	w.npcAddr = a
	w.addr[c] = a
	c.ID, c.Type = ncSelfID, creature.TypeNPC
	// uma estrada (BANK) encostada nas casas (x 32004 a 32009), com alguns
	// trechos bloqueados (BANK e UNPASS)
	for x := int32(32008); x <= 32016; x++ {
		for y := int32(32004); y <= 32012; y++ {
			tp := int32(259)
			if r.IntN(8) == 0 {
				tp = 261
			}
			w.putType(w.st.MapContainer(x, y, 7), tp)
		}
	}
	// um campo andável fora das casas, com vizinhos andáveis (para o passeio)
	walk := func(x, y int32) bool {
		return w.st.CoordinateFlag(x, y, 7, item.FlagBank) && !w.st.CoordinateFlag(x, y, 7, item.FlagUnpass) &&
			!w.st.CoordinateFlag(x, y, 7, item.FlagAvoid) && !w.st.IsHouse(x, y, 7)
	}
	var spots [][2]int32
	for x := int32(32001); x < 32030; x++ {
		for y := int32(32001); y < 32030; y++ {
			if walk(x, y) && (walk(x+1, y) || walk(x-1, y) || walk(x, y+1) || walk(x, y-1)) {
				spots = append(spots, [2]int32{x, y})
			}
		}
	}
	if r.IntN(2) == 0 { // perto de uma casa (MovePossible confere IsHouse)
		var nearHouse [][2]int32
		for _, s := range spots {
			if w.st.IsHouse(s[0]+2, s[1], 7) || w.st.IsHouse(s[0]-2, s[1], 7) || w.st.IsHouse(s[0], s[1]+2, 7) ||
				w.st.IsHouse(s[0], s[1]-2, 7) {
				nearHouse = append(nearHouse, s)
			}
		}
		if len(nearHouse) > 0 {
			spots = nearHouse
		}
	}
	if len(spots) > 0 {
		s := spots[r.IntN(len(spots))]
		c.Position.X, c.Position.Y = s[0], s[1]
	}
	c.Start, c.Radius = c.Position, 2
	w.write(a, le32(ncVtable))
	call(t, emu, "_ZN6vectorImEC1Eiii", a+ncQueue, 0, 9, 10)
	call(t, emu, "_ZN6vectorImEC1Eiii", a+ncTexts, 0, 9, 10)
	w.writeNPCCreature()
	w.n.Behaviour = w.db
	w.write(a+ncDB, le32(int32(w.dbAddr)))
	rcQM := w.extraQM
	w.extraQM = func() map[string]any {
		m := rcQM()
		m["TFindCreatures"] = append([]uint32{}, w.near...)
		return m
	}
	return w
}

// writeNPCCreature escreve os campos de TCreature do NPC.
func (w *ncWorld) writeNPCCreature() {
	c, a := w.n.Creature, w.npcAddr
	b := make([]byte, ncType+4-ncID)
	put := func(off int, v int32) { binary.LittleEndian.PutUint32(b[off-ncID:], uint32(v)) }
	put(ncID, int32(c.ID))
	copy(b[rcName-ncID:], append([]byte(c.Name), 0))
	for i, v := range []int32{c.Start.X, c.Start.Y, c.Start.Z, c.Position.X, c.Position.Y, c.Position.Z} {
		put(ncStart+4*i, v)
	}
	put(ncRadius, c.Radius)
	put(ncType, int32(c.Type))
	w.write(a+ncID, b)
	w.write(a+rcObject, le32(int32(c.Object)))
	w.write(a+ncLockToDo, []byte{byte(b01(c.LockToDo))})
}

// compareQueue confere a fila do NPC.
func (w *ncWorld) compareQueue(where string) {
	t := w.t
	b, err := w.emu.Read(w.npcAddr+ncQueue, ncQueueLen+4-ncQueue)
	if err != nil {
		t.Fatal(err)
	}
	u := func(off int) uint32 { return binary.LittleEndian.Uint32(b[off-ncQueue:]) }
	n := int(int32(u(ncQueueLen)))
	if n != len(w.n.Queue) {
		t.Fatalf("%s: fila de %d no Go, %d no original", where, len(w.n.Queue), n)
	}
	for i, q := range w.n.Queue {
		ids, err := w.emu.Read(u(ncQueue+0x1c)+4*uint32(i-int(int32(u(ncQueue+8)))), 4)
		if err != nil {
			t.Fatal(err)
		}
		ts, err := w.emu.Read(u(ncTexts+0x1c)+4*uint32(i-int(int32(u(ncTexts+8)))), 4)
		if err != nil {
			t.Fatal(err)
		}
		id := binary.LittleEndian.Uint32(ids)
		text := bdbReader{t, w.emu}.text(binary.LittleEndian.Uint32(ts))
		if id != q.ID || text != fromLatin1(q.Text) {
			t.Fatalf("%s: fila[%d] Go %d %q, original %d %q", where, i, q.ID, q.Text, id, text)
		}
	}
}

// ncEnv é o npc.NPCEnv do teste: o de reagir, com o comércio e a fila de
// verdade.
type ncEnv struct {
	rcEnv
	w *ncWorld
}

func (e ncEnv) GiveTo(n *npc.NPC, t item.ObjectType, amount int32) { n.GiveTo(t, amount, e) }
func (e ncEnv) GetMoney(n *npc.NPC, amount int32)                  { n.GetMoney(amount, e) }
func (e ncEnv) Enqueue(n *npc.NPC, id uint32, text string)         { n.Enqueue(id, &text, e) }
func (e ncEnv) GetCreature(id uint32) *creature.Creature           { return e.w.reg.Get(id) }
func (e ncEnv) Rotate(c *creature.Creature, dir int32) {
	e.w.rec(map[string]any{"fn": "Rotate", "cr": e.w.addr[c], "dir": dir})
}
func (e ncEnv) ToDoClear(c *creature.Creature) { e.w.ToDoClear(c) }
func (e ncEnv) ToDoYield(c *creature.Creature) {
	e.w.rec(map[string]any{"fn": "ToDoYield", "cr": e.w.addr[c]})
}
func (e ncEnv) ToDoGo(c *creature.Creature, x, y, z int32, dest bool, maxSteps int32) result.Result {
	return e.w.ToDoGo(c, x, y, z, dest, maxSteps)
}
func (e ncEnv) PlayersNear(n *npc.NPC) bool {
	e.w.rec(map[string]any{"fn": "TFindCreaturesNear", "rx": 10, "ry": 10, "id": n.Creature.ID, "mask": 1})
	return len(e.w.near) > 0
}
func (e ncEnv) Rand() int32 { return e.w.rnd.Int31() }
func (e ncEnv) CoordinateFlag(x, y, z int32, f item.Flag) bool {
	return e.w.st.CoordinateFlag(x, y, z, f)
}
func (e ncEnv) IsHouse(x, y, z int32) bool { return e.w.st.IsHouse(x, y, z) }
func (e ncEnv) CreateAtCreature(id uint32, t item.ObjectType, value uint32) result.Result {
	_, r := e.w.cvWorld.CreateAtCreature(id, t, value)
	return r
}
func (e ncEnv) CalculateChange(amount int32, one, hundred, ten *int32) {
	inf := e.w.info
	inf.Log = ncInfoLog{e}
	inf.Change(amount, one, hundred, ten)
}

// ncInfoLog é o log de CalculateChange: o print é um stub que registra.
type ncInfoLog struct{ e ncEnv }

func (l ncInfoLog) Error(text string)              { l.e.Error(text) }
func (l ncInfoLog) Print(level int32, text string) { l.e.Print(level, text) }

var _ objectinfo.Log = ncInfoLog{}

func (w *ncWorld) env() ncEnv { return ncEnv{rcEnv{w.rcWorld}, w} }

func (w *ncWorld) ncStep(r *rand.Rand, where string) {
	t := w.t
	var players []*creature.Creature
	for _, c := range w.registered {
		if c.Type == creature.TypePlayer {
			players = append(players, c)
		}
	}
	if len(players) == 0 {
		return
	}
	n, c := w.n, w.n.Creature
	// os jogadores perto ou longe do NPC
	for _, p := range players {
		p.Position.X, p.Position.Y = c.Position.X+r.Int32N(13)-6, c.Position.Y+r.Int32N(11)-5
		p.Position.Z = []int32{7, 7, 7, 6}[r.IntN(4)]
		if r.IntN(10) == 0 { // no mesmo campo (TurnToInterlocutor com dx = dy = 0)
			p.Position = c.Position
		}
		w.fields(p)
	}
	pick := func() uint32 {
		switch r.IntN(8) {
		case 0:
			return 4321 // ninguém
		case 1:
			return ncSelfID
		case 2, 3:
			return n.Interlocutor
		}
		return players[r.IntN(len(players))].ID
	}
	if r.IntN(2) == 0 {
		n.State = []int32{0, 1, 1, 3, 3, 4}[r.IntN(6)]
		n.Interlocutor = players[r.IntN(len(players))].ID
	}
	// a fila: às vezes mais gente, dos dois lados
	for k := r.IntN(3); k > 0 && r.IntN(5) == 0; k-- {
		id := players[r.IntN(len(players))].ID
		talk := rcTalk(r)
		w.same("Enqueue", call(t, w.emu, "_ZN4TNPC7EnqueueEmPc", w.npcAddr, id, emuclient.Str(talk)))
		n.Enqueue(id, &talk, w.env())
	}
	c.LockToDo = r.IntN(8) == 0
	c.Radius = 1 + r.Int32N(3)
	c.Start.Z = []int32{7, 7, 7, 7, 7, 6}[r.IntN(6)]
	w.writeNPCCreature()
	n.Topic, n.Price, n.Amount = r.Int32N(3), []int32{0, 10, 25, 99, 12345, 1000000, -7}[r.IntN(7)], r.Int32N(4)
	n.Type, n.Data = []int32{243, 244, 0}[r.IntN(3)], r.Int32N(3)
	w.round = 1000 + r.Uint32N(10)
	if r.IntN(3) == 0 {
		n.TalkEndRound = w.round - 32 + r.Uint32N(5) // a fronteira das 30 rodadas
	}
	w.writeNPC()
	if err := w.emu.WriteGlobalU32("RoundNr", w.round); err != nil {
		t.Fatal(err)
	}
	w.near = nil
	if r.IntN(3) != 0 {
		w.near = []uint32{players[0].ID}
	}
	w.inventory = map[string]int32{}
	for _, p := range players {
		for _, tp := range []int32{243, 244, 245, 269} {
			w.inventory[fmt.Sprintf("%d:%d", p.ID, tp)] = []int32{0, 0, 1, 3, 50, 150}[r.IntN(6)]
		}
	}
	w.createAtSeq = []int32{[]int32{0, 0, 0, 3}[r.IntN(4)], 0, 0, 0, 0, 0}
	w.createAtRet = nil
	w.delAtSeq = []int32{[]int32{0, 0, 3}[r.IntN(3)], 0, 0, 0}
	w.toDoGo = []int32{[]int32{0, 0, 1}[r.IntN(3)]}
	w.moveSeq = []int32{0, 0}
	w.gameTime = [2]int32{r.Int32N(24), r.Int32N(60)}
	w.pushAt()
	env := w.env()
	self := w.npcAddr
	b01 := func(v bool) int {
		if v {
			return 1
		}
		return 0
	}
	var o emuclient.Result
	switch op := r.IntN(18); op {
	case 0, 1, 2:
		speaker := pick()
		talk := rcTalk(r)
		var ta any = emuclient.Bytes(append([]byte(talk), make([]byte, 16)...))
		tp := &talk
		if r.IntN(40) == 0 {
			ta, tp = 0, nil
		}
		where += fmt.Sprintf(" TalkStimulus(%d, %q)", speaker, talk)
		o = call(t, w.emu, "_ZN4TNPC12TalkStimulusEmPc", self, speaker, ta)
		n.TalkStimulus(speaker, tp, env)
	case 3, 4, 15, 16, 17:
		where += " IdleStimulus"
		o = call(t, w.emu, "_ZN4TNPC12IdleStimulusEv", self)
		n.IdleStimulus(env)
	case 5, 14:
		id, kind := pick(), r.Int32N(2)
		if len(n.Queue) > 0 && r.IntN(2) == 0 {
			id = n.Queue[r.IntN(len(n.Queue))].ID
		}
		for _, q := range n.Queue { // alguém da fila que não existe: o original lê NULL com o tipo 1
			if w.reg.Get(q.ID) == nil && (q.ID == id || id == ncSelfID) {
				kind = 0
			}
		}
		where += fmt.Sprintf(" CreatureMoveStimulus(%d, %d)", id, kind)
		o = call(t, w.emu, "_ZN4TNPC20CreatureMoveStimulusEmi", self, id, int(kind))
		n.CreatureMoveStimulus(id, kind, env)
	case 6:
		id := players[r.IntN(len(players))].ID
		switch r.IntN(10) {
		case 0:
			id = 0
		case 1:
			id = 4321 // ninguém: IdleStimulus não o acha
		}
		talk := rcTalk(r)
		var ta any = emuclient.Str(talk)
		tp := &talk
		if r.IntN(15) == 0 {
			ta, tp = 0, nil
		}
		where += fmt.Sprintf(" Enqueue(%d, %q)", id, talk)
		o = call(t, w.emu, "_ZN4TNPC7EnqueueEmPc", self, id, ta)
		n.Enqueue(id, tp, env)
	case 7, 8:
		tp := []int32{0, 243, 244, 245, 269}[r.IntN(5)]
		amount := []int32{0, 1, 3, 150, -2, 250}[r.IntN(6)]
		if op == 7 {
			where += fmt.Sprintf(" GiveTo(%d, %d)", tp, amount)
			o = call(t, w.emu, "_ZN4TNPC6GiveToE10ObjectTypei", self, emuclient.Bytes(le32(tp)), int(amount))
			n.GiveTo(w.cat.Type(tp), amount, env)
		} else {
			where += fmt.Sprintf(" GetFrom(%d, %d)", tp, amount)
			o = call(t, w.emu, "_ZN4TNPC7GetFromE10ObjectTypei", self, emuclient.Bytes(le32(tp)), int(amount))
			n.GetFrom(w.cat.Type(tp), amount, env)
		}
	case 9:
		amount := []int32{0, 1, 99, 150, 12345, 1000000, 23456789, 50, 9950, 250}[r.IntN(10)]
		if r.IntN(2) == 0 {
			where += fmt.Sprintf(" GiveMoney(%d)", amount)
			o = call(t, w.emu, "_ZN4TNPC9GiveMoneyEi", self, int(amount))
			n.GiveMoney(amount, env)
		} else {
			where += fmt.Sprintf(" GetMoney(%d)", amount)
			o = call(t, w.emu, "_ZN4TNPC8GetMoneyEi", self, int(amount))
			n.GetMoney(amount, env)
		}
	case 10:
		x, y, z := c.Start.X+r.Int32N(9)-4, c.Start.Y+r.Int32N(9)-4, []int32{7, 7, 6}[r.IntN(3)]
		where += fmt.Sprintf(" MovePossible(%d,%d,%d)", x, y, z)
		o = call(t, w.emu, "_ZN4TNPC12MovePossibleEiiibb", self, int(x), int(y), int(z), 1, 0)
		if g := n.MovePossible(x, y, z, true, false, env); byte(o.EAX) != byte(b01(g)) {
			t.Fatalf("%s: Go %v, original %d", where, g, byte(o.EAX))
		}
	case 11:
		if r.IntN(4) == 0 {
			where += " DamageStimulus"
			o = call(t, w.emu, "_ZN4TNPC14DamageStimulusEmii", self, int(players[0].ID), 10, 1)
			n.DamageStimulus(players[0].ID, 10, 1)
			break
		}
		where += " TurnToInterlocutor"
		o = call(t, w.emu, "_ZN4TNPC18TurnToInterlocutorEv", self)
		n.TurnToInterlocutor(env)
	case 12:
		state, yield := r.Int32N(5), r.IntN(2) == 0
		where += fmt.Sprintf(" ChangeState(%d, %v)", state, yield)
		o = call(t, w.emu, "_ZN4TNPC11ChangeStateE5STATEb", self, int(state), b01(yield))
		n.ChangeState(state, yield, env)
	default:
		state, yield := r.Int32N(5), r.IntN(2) == 0
		var target *creature.Creature
		var ta any = 0
		switch r.IntN(4) {
		case 0:
		case 1:
			target = players[0]
			ta = w.addr[target]
		default:
			target = c
			ta = self
		}
		where += fmt.Sprintf(" ChangeNPCState(%v, %d, %v)", target != nil, state, yield)
		o = call(t, w.emu, "_Z14ChangeNPCStateP9TCreatureib", ta, int(state), b01(yield))
		npc.ChangeNPCState(target, state, yield, func(*creature.Creature) *npc.NPC { return n }, env)
	}
	var logs []string
	for _, x := range o.Output {
		if strings.HasPrefix(x[0], "log:") {
			logs = append(logs, strings.TrimPrefix(x[0], "log:")+": "+x[1])
		}
	}
	if !slices.Equal(logs, w.logs) {
		t.Fatalf("%s: logs Go %q, original %q", where, w.logs, logs)
	}
	w.logs = nil
	w.same(where, o)
	w.compareNPC(where)
	w.compareQueue(where)
}

func TestNPCConversationAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 20
	if testing.Short() {
		worlds = 2
	}
	inShards(t, 2, worlds, 621, 622, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newNcWorld(t, emu, r)
			for n := 0; n < 200; n++ {
				if n > 0 && n%50 == 0 { // um banco novo
					w.compile(r)
					w.n.Behaviour = w.db
					w.write(w.npcAddr+ncDB, le32(int32(w.dbAddr)))
				}
				w.ncStep(r, fmt.Sprintf("mundo %d op %d\n%s\n", k, n, w.scriptSrc))
			}
		}
	})
}

