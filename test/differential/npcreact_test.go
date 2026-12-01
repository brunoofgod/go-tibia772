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
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Reagir (crnonpl.c, fatia 2): TBehaviourDatabase::evaluate e react, no
// mundo das magias, com um NPC sintético na memória do emulador, um banco
// de regras sorteado (compilado nos dois lados) feito para casar com as
// falas sorteadas, e o resto do NPC, os ToDo, o dinheiro, o DeleteAtCreature
// e o TMonster como stubs.

const (
	rcNPCSize      = 0x340
	rcName         = 0x214
	rcPos          = 0x270
	rcObject       = 0x2d0
	rcState        = 0x31c // State, Interlocutor, Topic, Price, Amount, Type, Data, TalkEnd
	rcRacesDefined = 6     // as raças 1 a 5 têm nome
)

type rcWorld struct {
	*csWorld
	n         *npc.NPC
	npcAddr   uint32
	db        *npc.BehaviourDatabase
	dbAddr    uint32
	moneySeq  []int32
	delAtSeq  []int32
	gameTime  [2]int32
	rsf       uint32
	scriptSrc string
}

func newRcWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *rcWorld {
	t.Helper()
	w := &rcWorld{csWorld: newCsWorld(t, emu, r)}
	for _, fn := range []string{"_ZN9TCreature8ToDoTalkEiPcS0_b", "_ZN9TCreature15ToDoChangeStateEi",
		"_ZN9TCreature8ToDoWaitEi", "_ZN9TCreature9ToDoStartEv", "_ZN4TNPC6GiveToE10ObjectTypei", "_ZN4TNPC8GetMoneyEi",
		"_ZN4TNPC7EnqueueEmPc", "_ZN7TPlayer10LearnSpellEi", "_ZN7TPlayer8SaveDataEv",
		"_Z19CountInventoryMoneym", "_Z16DeleteAtCreaturem10ObjectTypeim", "_ZN8TMonsterC1Eiiiiim", "_Z7GetTimeRiS_",
		"_Z5printiPcz", "_ZN7TPlayer22GetEffectiveProfessionEv"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	// as raças com nome (Summon só cria as que têm)
	for race := 1; race < rcRacesDefined; race++ {
		name := fmt.Sprintf("race%d", race)
		w.races.Data[race].Name = name
		w.write(raceData+uint32(race*rdSize), append([]byte(name), 0))
	}
	// o NPC: os campos que react lê, num bloco próprio
	mem := make([]byte, rcNPCSize)
	a, err := emu.Alloc(len(mem), mem)
	if err != nil {
		t.Fatal(err)
	}
	host := w.registered[0]
	c := &creature.Creature{Name: "Npc " + fmt.Sprint(r.IntN(100)), Position: world.Point{X: 32005, Y: 32006, Z: 7},
		Object: host.Object}
	w.npcAddr, w.n = a, &npc.NPC{Nonplayer: npc.Nonplayer{Creature: c}}
	w.addr[c] = a
	b := make([]byte, 0x2d4-rcName)
	copy(b, c.Name)
	put := func(off int, v int32) { binary.LittleEndian.PutUint32(b[off-rcName:], uint32(v)) }
	put(rcPos, c.Position.X)
	put(rcPos+4, c.Position.Y)
	put(rcPos+8, c.Position.Z)
	put(rcObject, int32(c.Object))
	w.write(a+rcName, b)
	// o NodeTable (InitNonplayer)
	list, err := emu.Alloc(8, nil)
	if err != nil {
		t.Fatal(err)
	}
	store, err := emu.Alloc(8, le32(int32(list)))
	if err != nil {
		t.Fatal(err)
	}
	if err := emu.WriteGlobalU32("NodeTable", store); err != nil {
		t.Fatal(err)
	}
	w.compile(r)
	csQM := w.extraQM
	w.extraQM = func() map[string]any {
		m := csQM()
		m["CountInventoryMoneySeq"] = append([]int32{}, w.moneySeq...)
		m["DeleteAtCreatureSeq"] = append([]int32{}, w.delAtSeq...)
		m["GameTime"] = []int32{w.gameTime[0], w.gameTime[1]}
		real := map[string]any{}
		for c, v := range w.realProf {
			real[fmt.Sprint(w.addr[c])] = v
		}
		m["RealProfession"] = real
		return m
	}
	return w
}

// rcCondition sorteia uma condição (as que casam com as falas do teste).
func rcCondition(r *rand.Rand) string {
	switch r.IntN(14) {
	case 0, 1, 2, 3:
		return fmt.Sprintf("%q", []string{"hi", "hello$", "bye", "name", "job", "yes", "no", "trade", "buy", "sell$",
			"Hel", "trade$", ""}[r.IntN(13)])
	case 4, 5:
		return []string{"address", "busy", "vanish", "male", "female", "knight", "paladin", "sorcerer", "druid",
			"premium", "promoted", "pzblock", "nonpvp", "pvpenforced"}[r.IntN(14)]
	case 6: // escolhe a regra na hora: raro, senão domina
		if r.IntN(6) == 0 {
			return "!"
		}
		return "address"
	case 7, 8:
		return fmt.Sprintf("%%%d", 1+r.IntN(3))
	default:
		return []string{"Topic=1", "Topic=2", "Price>=10", "CountMoney>=Price", "Count(243)>0", "Level>5",
			"QuestValue(5)=1", "SpellKnown(3)=1", "Random(1,3)=2", "5<%1", "1<%2", "HP>100", "Poison>0", "Burning<5",
			"MagLevel>=Amount", "Type=Data", "SpellLevel(4)>2", "Amount*Price<>500", "0<%3", "Count(Type)>=Amount",
			"Topic-1<Data+2", "Amount<=1", "Topic<=Data", "pzblock", "1<%5", "HP<=60", "Topic-Data>0", "0=%1",
			"Random(Topic,3)>1", "Level>=HP", "QuestValue(Topic)>0"}[r.IntN(31)]
	}
}

func rcAction(r *rand.Rand) string {
	switch r.IntN(30) {
	case 0, 1, 2, 3, 18, 19:
		return fmt.Sprintf("%q", []string{"Hello, %N!", "Bye.", "%P gold for %A?", "It is %T.", "%%x %", "%Q",
			strings.Repeat("long ", 52), strings.Repeat("%N", 9) + strings.Repeat(".", 220), "Ok."}[r.IntN(9)])
	case 4, 5:
		return []string{"Topic=", "Price=", "Amount=", "Type=", "Data="}[r.IntN(5)] +
			[]string{"1", "2", "%1*10", "%1", "Price+5", "%2", "Random(1,3)", "CountMoney", "Count(244)", "0 - 3", "%7"}[r.IntN(11)]
	case 6:
		return "HP=" + []string{"HP-50", "0", "HP+10", "%1"}[r.IntN(4)]
	case 7:
		return []string{"SetQuestValue(5,1)", "SetQuestValue(%1,Topic)", "Burning(10,3)", "Burning(0,2)",
			"Poison(%1,2)", "Poison(Poison,4)", "Burning(1,1)"}[r.IntN(7)]
	case 8, 9:
		return []string{"EffectMe(13)", "EffectOpp(14)", "Profession(" + fmt.Sprint(r.IntN(5)) + ")", "TeachSpell(3)",
			"Summon(" + fmt.Sprint([]int{1, 2, 5, 6, 0, 600, 511, 9}[r.IntN(8)]) + ")", "Create(243)", "Create(99999)",
			"Delete(244)", "Delete(Type)", "Create(Type)"}[r.IntN(10)]
	case 10, 11:
		return []string{"CreateMoney", "DeleteMoney", "Queue", "Idle", "NOP"}[r.IntN(5)]
	case 12:
		return "*"
	case 13:
		return []string{"Teleport(32005,32007,7)", "Teleport(%1,32001,7)", "StartPosition(32001,32002,7)"}[r.IntN(3)]
	case 14, 15:
		return "Idle"
	case 16:
		return "Summon(" + fmt.Sprint(1+r.IntN(rcRacesDefined)) + ")"
	case 17:
		return "Profession(" + fmt.Sprint(r.IntN(13)) + ")"
	case 20:
		return []string{"Delete(244)", "Delete(Type)", "DeleteMoney", "CreateMoney"}[r.IntN(4)]
	case 21:
		return []string{"Burning(%1,3)", "Poison(Random(0,25),2)", "Burning(Topic,Amount)"}[r.IntN(3)]
	default:
		return fmt.Sprintf("%q", "Text")
	}
}

// compile sorteia o banco de regras e o compila nos dois lados.
func (w *rcWorld) compile(r *rand.Rand) {
	t := w.t
	var b strings.Builder
	b.WriteString("{\n")
	for i, n := 0, 3+r.IntN(12); i < n; i++ {
		var conds, acts []string
		if r.IntN(25) != 0 {
			for j := 1 + r.IntN(3); j > 0; j-- {
				conds = append(conds, rcCondition(r))
			}
		}
		if r.IntN(4) != 0 { // a regra escolhida aparece na fala
			acts = append(acts, fmt.Sprintf("%q", fmt.Sprintf("regra %d", i)))
		}
		for j := 1 + r.IntN(4); j > 0; j-- {
			a := rcAction(r)
			if a == "*" && i == 0 { // na primeira regra, "no previous pattern"
				a = "Idle"
			}
			acts = append(acts, a)
		}
		fmt.Fprintf(&b, "%s -> %s\n", strings.Join(conds, ","), strings.Join(acts, ", "))
	}
	b.WriteString("}\n")
	w.scriptSrc = b.String()
	files := memFiles{"/n/r.npc": w.scriptSrc}
	if err := w.emu.OS(map[string]any{"files": files.hex()}); err != nil {
		t.Fatal(err)
	}
	var logs []string
	rd := script.NewReader(files.scriptEnv(&logs))
	if err := script.Catch(func() { rd.Open("/n/r.npc"); w.db = npc.NewBehaviourDatabase(rd) }); err != nil {
		t.Fatalf("%v\n%s", err, w.scriptSrc)
	}
	rd.Destroy()
	var err error
	if w.rsf, err = w.emu.Alloc(readScriptSize, nil); err != nil {
		t.Fatal(err)
	}
	if w.dbAddr, err = w.emu.Alloc(bdbSize, nil); err != nil {
		t.Fatal(err)
	}
	call(t, w.emu, "_ZN15TReadScriptFileC1Ev", w.rsf)
	call(t, w.emu, "_ZN15TReadScriptFile4openEPc", w.rsf, emuclient.Str("/n/r.npc"))
	if o := call(t, w.emu, "_ZN18TBehaviourDatabaseC1ER15TReadScriptFile", w.dbAddr, w.rsf); o.Thrown != nil {
		t.Fatalf("o original lançou %v\n%s", o.Thrown, w.scriptSrc)
	}
	call(t, w.emu, "_ZN15TReadScriptFileD1Ev", w.rsf)
	bdbReader{t, w.emu}.compare("banco", w.dbAddr, w.db)
}

// rcTalk sorteia uma fala.
func rcTalk(r *rand.Rand) string {
	var words []string
	for i, n := 0, r.IntN(7); i < n; i++ {
		words = append(words, []string{"hi", "hello", "Hello!", "HELLO", "bye", "name", "job", "yes", "no", "trade",
			"buy", "sell", "sellx", "3", "25", "700", "1000000", "99999999999", "x5", "5x", "%", "hi,", "0", "2"}[r.IntN(24)])
	}
	return strings.Join(words, []string{" ", "  ", "\t"}[r.IntN(3)])
}

// writeNPC escreve os campos da conversa do NPC.
func (w *rcWorld) writeNPC() {
	n := w.n
	b := make([]byte, 0)
	for _, v := range []int32{n.State, int32(n.Interlocutor), n.Topic, n.Price, n.Amount, n.Type, n.Data, int32(n.TalkEndRound)} {
		b = append(b, le32(v)...)
	}
	w.write(w.npcAddr+rcState, b)
}

func (w *rcWorld) compareNPC(where string) {
	n := w.n
	b, err := w.emu.Read(w.npcAddr+rcState, 32)
	if err != nil {
		w.t.Fatal(err)
	}
	var g [8]int32
	for i := range g {
		g[i] = int32(binary.LittleEndian.Uint32(b[4*i:]))
	}
	e := [8]int32{n.State, int32(n.Interlocutor), n.Topic, n.Price, n.Amount, n.Type, n.Data, int32(n.TalkEndRound)}
	if g != e {
		w.t.Fatalf("%s: NPC Go %v, original %v (State Interlocutor Topic Price Amount Type Data TalkEnd)", where, e, g)
	}
}

// rcEnv é o npc.ReactEnv do teste.
type rcEnv struct{ w *rcWorld }

func (e rcEnv) GetPlayer(id uint32) *creature.Creature { return e.w.GetPlayer(id) }
func (e rcEnv) Error(text string)                      { e.w.errs = append(e.w.errs, text) }
func (e rcEnv) Print(level int32, text string) {
	e.w.rec(map[string]any{"fn": "print", "level": level, "text": fromLatin1(text)})
}
func (e rcEnv) Log(file, text string)              { e.w.mvWorld.Log(file, text) }
func (e rcEnv) Catalog() *item.Catalog             { return e.w.cat }
func (e rcEnv) RoundNr() uint32                    { return e.w.round }
func (e rcEnv) GameTime() (int32, int32)           { return e.w.gameTime[0], e.w.gameTime[1] }
func (e rcEnv) WorldType() int32                   { return e.w.worldType }
func (e rcEnv) CheckRight(id uint32, r int32) bool { return e.w.CheckRight(id, r) }
func (e rcEnv) EffectiveProfession(p *creature.Creature) uint8 {
	return e.w.effProf[p]
}
func (e rcEnv) RealProfession(p *creature.Creature) uint8 { return e.w.realProf[p] }
func (e rcEnv) CountInventoryObjects(id uint32, t item.ObjectType, value uint32) int32 {
	return e.w.CountInventoryObjects(id, t, value)
}
func (e rcEnv) CountInventoryMoney(id uint32) int32 {
	e.w.rec(map[string]any{"fn": "CountInventoryMoney", "id": id})
	return popInt(&e.w.moneySeq)
}
func (e rcEnv) SpellKnown(p *creature.Creature, nr int32) bool { return e.w.SpellKnown(p, nr) }
func (e rcEnv) SpellLevel(nr int32) int32                      { return e.w.magic.SpellLevel(nr) }
func (e rcEnv) Random(min, max int32) int32 {
	return kernel.RandomBetween(e.w.rnd, min, max) // o random de verdade, com o gerador espelhado
}
func (e rcEnv) QuestValue(p *creature.Creature, nr int32) int32 {
	return e.w.QuestValue(p, nr)
}
func (e rcEnv) SetQuestValue(p *creature.Creature, nr, v int32) { e.w.SetQuestValue(p, nr, v) }
func (e rcEnv) SetProfession(p *creature.Creature, prof uint8)  { e.w.SetProfession(p, prof) }
func (e rcEnv) LearnSpell(p *creature.Creature, nr int32) {
	e.w.rec(map[string]any{"fn": "LearnSpell", "cr": e.w.addr[p], "nr": nr})
}
func (e rcEnv) Death(p *creature.Creature) {
	// as criaturas do mundo de teste têm a vtable de TCreature: o virtual
	// Death cai no TCreature::Death (o stub)
	e.w.rec(map[string]any{"fn": "CreatureDeath", "cr": e.w.addr[p]})
}
func (e rcEnv) SaveData(p *creature.Creature) {
	e.w.rec(map[string]any{"fn": "SaveData", "cr": e.w.addr[p]})
}
func (e rcEnv) ToDoWait(c *creature.Creature, ms int32) {
	e.w.rec(map[string]any{"fn": "ToDoWait", "cr": e.w.addr[c], "ms": ms})
}
func (e rcEnv) ToDoTalk(c *creature.Creature, mode int32, text string) {
	e.w.rec(map[string]any{"fn": "ToDoTalk", "cr": e.w.addr[c], "mode": mode, "addressee": 0, "text": fromLatin1(text), "spam": 0})
}
func (e rcEnv) ToDoStart(c *creature.Creature) {
	e.w.rec(map[string]any{"fn": "ToDoStart", "cr": e.w.addr[c]})
}
func (e rcEnv) ToDoChangeState(c *creature.Creature, state int32) {
	e.w.rec(map[string]any{"fn": "ToDoChangeState", "cr": e.w.addr[c], "state": state})
}
func (e rcEnv) GraphicalEffect(obj world.Object, effect int32) {
	e.w.tcWorld.GraphicalEffect(obj, effect)
}
func (e rcEnv) GraphicalEffectAt(x, y, z, effect int32) { e.w.atWorld.GraphicalEffect(x, y, z, effect) }
func (e rcEnv) RaceDefined(race int32) bool             { return e.w.races.Data[race].Name != "" }
func (e rcEnv) SearchFreeField(x, y, z *int32, maxDist int32, house uint16, jump bool) bool {
	return e.w.mvWorld.SearchFreeField(x, y, z, maxDist, house, jump)
}
func (e rcEnv) NewMonster(race, x, y, z, home int32, master uint32) {
	e.w.rec(map[string]any{"fn": "NewMonster", "race": race, "x": x, "y": y, "z": z, "home": home, "master": master})
}
func (e rcEnv) GiveTo(n *npc.NPC, t item.ObjectType, amount int32) {
	e.w.rec(map[string]any{"fn": "GiveTo", "npc": e.w.npcAddr, "type": t.ID(), "amount": amount})
}
func (e rcEnv) GetMoney(n *npc.NPC, amount int32) {
	e.w.rec(map[string]any{"fn": "GetMoney", "npc": e.w.npcAddr, "amount": amount})
}
func (e rcEnv) Enqueue(n *npc.NPC, id uint32, text string) {
	e.w.rec(map[string]any{"fn": "Enqueue", "npc": e.w.npcAddr, "id": id, "text": fromLatin1(text)})
}
func (e rcEnv) DeleteAtCreature(id uint32, t item.ObjectType, amount int32, value uint32) result.Result {
	e.w.rec(map[string]any{"fn": "DeleteAtCreature", "id": id, "type": t.ID(), "amount": amount, "value": value})
	return result.Result(popInt(&e.w.delAtSeq))
}
func (e rcEnv) Move(id uint32, obj, dest world.Object, count int32, flag bool, ignore world.Object) result.Result {
	return e.w.Move(id, obj, dest, count, flag, ignore)
}
func (e rcEnv) MapContainer(x, y, z int32) world.Object { return e.w.st.MapContainer(x, y, z) }

func (w *rcWorld) rcStep(r *rand.Rand, where string) {
	t := w.t
	var players []*creature.Creature
	for _, c := range w.registered {
		if c.Type == creature.TypePlayer {
			players = append(players, c)
		}
	}
	if len(players) == 0 { // o mundo sorteou só monstros e NPCs
		return
	}
	p := players[r.IntN(len(players))]
	n := w.n
	n.Interlocutor = p.ID
	if r.IntN(20) == 0 {
		n.Interlocutor = 4321 // ninguém
	}
	n.State = r.Int32N(5)
	n.Topic, n.Price, n.Amount = r.Int32N(3), []int32{0, 10, 25, 99, 12345, 1000000, -7}[r.IntN(7)], r.Int32N(4)
	n.Type, n.Data, n.TalkEndRound = []int32{243, 244, 99999, 0}[r.IntN(4)], r.Int32N(3), r.Uint32N(50)
	w.writeNPC()
	p.Sex = 1 + r.Int32N(2)
	w.round = 1000 + r.Uint32N(10)
	if err := w.emu.WriteGlobalU32("RoundNr", w.round); err != nil {
		t.Fatal(err)
	}
	p.EarliestProtectionZoneRound = w.round - 2 + r.Uint32N(4)
	w.fields(p)
	w.setSkill(p, 2, []int32{1, 60, 120, 300}[r.IntN(4)], 1000) // a vida
	for _, nr := range []int{17, 18} {
		s := p.Skills.Skills[nr]
		s.Cycle = []int32{0, 0, 3, 20}[r.IntN(4)]
		w.write(w.skAddr[s]+52, le32(s.Cycle))
	}
	w.worldType = r.Int32N(3)
	if err := w.emu.WriteGlobalU32("WorldType", uint32(w.worldType)); err != nil {
		t.Fatal(err)
	}
	w.rights[fmt.Sprintf("%d:0", p.ID)] = r.IntN(2) == 0
	w.effProf[p] = uint8(r.IntN(5))
	w.realProf[p] = []uint8{0, 1, 4, 10, 12}[r.IntN(5)]
	w.known = map[string]bool{fmt.Sprintf("%d:3", w.addr[p]): r.IntN(2) == 0}
	w.inventory = map[string]int32{}
	for _, tp := range []int32{243, 244, 0} {
		w.inventory[fmt.Sprintf("%d:%d", p.ID, tp)] = r.Int32N(4)
	}
	w.questSeq = []int32{r.Int32N(2), r.Int32N(2), r.Int32N(2), r.Int32N(2)}
	w.moneySeq = []int32{r.Int32N(40), r.Int32N(40), r.Int32N(40)}
	w.moveSeq = []int32{[]int32{0, 0, 2}[r.IntN(3)], 0}
	w.delAtSeq = []int32{[]int32{0, 0, 3}[r.IntN(3)], 0, 0}
	w.gameTime = [2]int32{r.Int32N(24), r.Int32N(60)}
	w.pushAt()
	talk := rcTalk(r)
	sit := npc.Situation(r.IntN(5))
	where += fmt.Sprintf(" react(%q, situação %d, NPC %+v)", talk, sit, *n)
	var ta any = emuclient.Bytes(append([]byte(talk), make([]byte, 16)...)) // zeros depois do fim
	tp := &talk
	if r.IntN(40) == 0 {
		ta, tp = 0, nil
	}
	o := call(t, w.emu, "_ZN18TBehaviourDatabase5reactEP4TNPCPc9SITUATION", w.dbAddr, w.npcAddr, ta, int(sit))
	w.db.React(n, tp, sit, rcEnv{w})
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
	w.compareCreature(where+" interlocutor", p)
	w.compareSkillList(where+" interlocutor", p, 2, 17, 18)
}

func TestNPCReactAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 20
	if testing.Short() {
		worlds = 2
	}
	inShards(t, 2, worlds, 611, 612, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newRcWorld(t, emu, r)
			for n := 0; n < 200; n++ {
				if n > 0 && n%40 == 0 { // um banco novo a cada 40 falas
					w.compile(r)
				}
				w.rcStep(r, fmt.Sprintf("mundo %d op %d\n%s\n", k, n, w.scriptSrc))
			}
		}
	})
}
