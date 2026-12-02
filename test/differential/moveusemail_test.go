package differential

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/moveuse"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Depots e cartas (moveuse.c, fatia 5): LoadDepotBox, SaveDepotBox,
// SendMail e SendMails, no mapa das caixas, com CountObjects, SaveObjects e
// a fila de cartas de verdade, e GetCreature(id), LoadDepot, SaveDepot,
// GetDepotNumber, GetDepotSize, CheckRight, IdentifyPlayer,
// GetCharacterID, LoadCharacterOrder, Move, Change, Delete, SendMessage, as
// strings dinâmicas e print como stubs.

// mailSrv tem as cartas, os pacotes e a etiqueta.
var mailSrv = depotSrv + `TypeID = 121
Name = "a letter"
Flags = {Text, Write, Take}
Attributes = {Meaning=25}
TypeID = 122
Name = "a stamped letter"
Flags = {Text, Take}
Attributes = {Meaning=26}
TypeID = 123
Name = "a parcel"
Flags = {Container, Take}
Attributes = {Meaning=22}
TypeID = 124
Name = "a stamped parcel"
Flags = {Container, Take}
Attributes = {Meaning=23}
TypeID = 125
Name = "a label"
Flags = {Text, Write, Take}
Attributes = {Meaning=24}
`

const (
	mlLetter = 121
	mlParcel = 123
	mlLabel  = 125

	mlDelayedMail = 0x081c0720 // o vector<TDelayedMail>
	mlThread      = 1000       // o getpid do emulador

	mlPlayerSize = 0x400
	mlID         = 0x208
	mlName       = 0x214
	mlType       = 0x28c
	mlConn       = 0x318
	mlDepot      = 0x39c
	mlDepotNr    = 0x3a0
	mlDepotSpace = 0x3a4
	mlData       = 0x3ac
)

// mlTowns são as cidades do teste (Edron não tem depot; Kazordoon dá um
// número inválido).
var mlTowns = map[string]int32{"Thais": 0, "Carlin": 1, "Venore": 8, "Kazordoon": 9}

type mlPlayer struct {
	p          *player.Player
	addr, data uint32 // o TPlayer e a TPlayerData do emulador
	conn       uint32
}

type mlWorld struct {
	*depotWorld
	db      *moveuse.Database
	players []*mlPlayer
	byC     map[*creature.Creature]*mlPlayer
	byAddr  map[uint32]*mlPlayer
	words   map[uint32]string
	calls   []string
	premium []string

	firstMode               bool // GetFirstContainerObject é o stub (SaveDepotBox)
	moveSq, changeSq, delSq []int32
	identSq                 [][2]int64
	charSq, sizeSq, firstSq []int32
}

func newMlWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *mlWorld {
	t.Helper()
	w := &mlWorld{depotWorld: &depotWorld{houseWorld: newHouseWorld(t, emu, mailSrv)}, db: &moveuse.Database{},
		byC: map[*creature.Creature]*mlPlayer{}, byAddr: map[uint32]*mlPlayer{}, words: map[uint32]string{},
	}
	for _, fn := range []string{"_Z5printiPcz", "_Z11GetCreaturem", "_Z9LoadDepotP11TPlayerDatai6Object",
		"_Z9SaveDepotP11TPlayerDatai6Object", "_Z14GetDepotNumberPc", "_Z12GetDepotSizeib", "_Z10CheckRightm5RIGHT",
		"_Z14IdentifyPlayerPcbbRP7TPlayer", "_Z14GetCharacterIDPc", "_Z18LoadCharacterOrderm",
		"_Z11SendMessageP11TConnectioniPcz", "_Z4Movem6ObjectS_ibS_",
		"_Z6Change6Object10ObjectTypem", "_Z6Delete6Objecti"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	call(t, emu, "_GLOBAL__I_MoveUseConditions") // a fila de cartas
	names := []string{"Alice", "Bob Stone", "Carla", "Duke"}
	for k, name := range names {
		mp := &mlPlayer{p: &player.Player{}, conn: uint32(0xa000 + 16*k)}
		p := mp.p
		p.ID, p.Name, p.Type = uint32(0x40000001+k), name, creature.TypePlayer
		if k == 3 {
			p.Type = creature.Type(1) // não é jogador
		}
		p.Depot = world.None
		if r.IntN(2) == 0 {
			w.premium = append(w.premium, fmt.Sprintf("%d:0", p.ID))
		}
		d := &player.Data{CharacterID: p.ID, Locked: mlThread, Name: name}
		switch r.IntN(8) {
		case 0:
			d.CharacterID = 0 // o slot vazio
		case 1:
			d.Locked = 77 // travado por outra thread
		}
		p.Data = d
		var err error
		if mp.data, err = emu.Alloc(pdSize, encodePlayerData(d)); err != nil {
			t.Fatal(err)
		}
		w.write(mp.data+pdLocked, le32(d.Locked))
		w.write(mp.data, le32(int32(d.CharacterID)))
		for nr := range d.Depots {
			if r.IntN(3) != 0 {
				d.Depots[nr] = make([]byte, r.IntN(6))
				for i := range d.Depots[nr] {
					d.Depots[nr][i] = byte(r.IntN(256))
				}
				w.setDepot(mp.data, nr, d.Depots[nr])
			}
		}
		if mp.addr, err = emu.Alloc(mlPlayerSize, nil); err != nil {
			t.Fatal(err)
		}
		w.write(mp.addr+mlID, le32(int32(p.ID)))
		w.write(mp.addr+mlName, append([]byte(name), 0))
		w.write(mp.addr+mlType, le32(int32(p.Type)))
		w.write(mp.addr+mlConn, le32(int32(mp.conn)))
		w.write(mp.addr+mlData, le32(int32(mp.data)))
		w.players = append(w.players, mp)
		w.byC[&p.Creature], w.byAddr[mp.addr] = mp, mp
		w.writeDepot(mp)
	}
	// algumas cartas já na fila (umas com depot inválido, uma sem dados)
	for n := r.IntN(5); n > 0; n-- {
		m := moveuse.DelayedMail{CharacterID: w.players[r.IntN(len(w.players))].p.ID,
			DepotNumber: []int32{0, 1, 2, 8, -1, 9}[r.IntN(6)]}
		if r.IntN(6) != 0 {
			m.Data = make([]byte, 1+r.IntN(8))
			for i := range m.Data {
				m.Data[i] = byte(r.IntN(256))
			}
		}
		w.pushMail(m)
	}
	return w
}

func (w *mlWorld) write(addr uint32, b []byte) {
	if err := w.emu.Write(addr, b); err != nil {
		w.t.Fatal(err)
	}
}

func (w *mlWorld) writeDepot(mp *mlPlayer) {
	w.write(mp.addr+mlDepot, append(append(le32(int32(mp.p.Depot)), le32(mp.p.DepotNr)...), le32(mp.p.DepotSpace)...))
}

func (w *mlWorld) mailAddr(i int) uint32 {
	return call(w.t, w.emu, "_ZN6vectorI12TDelayedMailEclEi", uint32(mlDelayedMail), int32(i)).EAX
}

// pushMail põe uma carta no fim da fila nos dois lados.
func (w *mlWorld) pushMail(m moveuse.DelayedMail) {
	t := w.t
	var p uint32
	if m.Data != nil {
		var err error
		if p, err = w.emu.Alloc(len(m.Data), m.Data); err != nil {
			t.Fatal(err)
		}
	}
	a := w.mailAddr(len(w.db.DelayedMails))
	w.write(a, append(append(append(le32(int32(m.CharacterID)), le32(m.DepotNumber)...), le32(int32(p))...),
		le32(int32(len(m.Data)))...))
	w.db.DelayedMails = append(w.db.DelayedMails, m)
	if err := w.emu.WriteGlobalU32("DelayedMails", uint32(len(w.db.DelayedMails))); err != nil {
		t.Fatal(err)
	}
}

func (w *mlWorld) rec(m map[string]any) { w.calls = append(w.calls, canon(m)) }

// mlEnv é o mundo dos depots e das cartas.
type mlEnv struct{ w *mlWorld }

func (e mlEnv) Error(text string)                            { e.w.log.Error(text) }
func (e mlEnv) Exists(obj world.Object) bool                 { return e.w.st.Exists(obj) }
func (e mlEnv) Type(obj world.Object) item.ObjectType        { return e.w.st.Type(obj) }
func (e mlEnv) Container(obj world.Object) world.Object      { return e.w.st.Container(obj) }
func (e mlEnv) Next(obj world.Object) world.Object           { return e.w.st.Next(obj) }
func (e mlEnv) Coordinates(obj world.Object) (x, y, z int32) { return e.w.st.Coordinates(obj) }
func (e mlEnv) Attribute(obj world.Object, a item.InstanceAttribute) uint32 {
	return e.w.st.Attribute(obj, a)
}
func (e mlEnv) MapContainer(int32, int32, int32) world.Object                    { panic("não usado") }
func (e mlEnv) MapContainerOf(world.Object) world.Object                         { panic("não usado") }
func (e mlEnv) ObjectCreatureID(world.Object) uint32                             { panic("não usado") }
func (e mlEnv) CoordinateFlag(int32, int32, int32, item.Flag) bool               { panic("não usado") }
func (e mlEnv) JumpPossible(int32, int32, int32, bool) bool                      { panic("não usado") }
func (e mlEnv) FindPlayers(int32, int32, int32, int32) []uint32                  { panic("não usado") }
func (e mlEnv) PlayerConnection(uint32) (any, bool)                              { panic("não usado") }
func (e mlEnv) ConnectionPosition(any) (int32, int32, int32)                     { panic("não usado") }
func (e mlEnv) SendTalk(any, uint32, string, int32, int32, int32, int32, string) { panic("não usado") }
func (e mlEnv) Create(world.Object, item.ObjectType, uint32) (world.Object, result.Result) {
	panic("não usado")
}
func (e mlEnv) CreateAtCreature(uint32, item.ObjectType, uint32) (world.Object, result.Result) {
	panic("não usado")
}
func (e mlEnv) Change(obj world.Object, t item.ObjectType, value uint32) result.Result {
	e.w.rec(map[string]any{"fn": "ChangeType", "obj": uint32(obj), "type": t.ID(), "value": value})
	return result.Result(popInt(&e.w.changeSq))
}
func (e mlEnv) Move(cr uint32, obj, dest world.Object, count int32, _ bool, _ world.Object) result.Result {
	e.w.rec(map[string]any{"fn": "Move", "cr": cr, "obj": uint32(obj), "dest": uint32(dest), "count": count})
	return result.Result(popInt(&e.w.moveSq))
}
func (e mlEnv) Delete(obj world.Object, count int32) result.Result {
	e.w.rec(map[string]any{"fn": "Delete", "obj": uint32(obj), "count": count})
	return result.Result(popInt(&e.w.delSq))
}
func (e mlEnv) Catalog() *item.Catalog { return e.w.cat }
func (e mlEnv) CreatureByID(id uint32) *creature.Creature {
	for _, mp := range e.w.players {
		if mp.p.ID == id {
			return &mp.p.Creature
		}
	}
	return nil
}
func (e mlEnv) Player(c *creature.Creature) *player.Player { return e.w.byC[c].p }
func (e mlEnv) FirstContainerObject(con world.Object) world.Object {
	if !e.w.firstMode {
		return e.w.st.FirstInContainer(con)
	}
	e.w.rec(map[string]any{"fn": "GetFirstContainerObject", "con": uint32(con)})
	return world.Object(popInt(&e.w.firstSq))
}
func (e mlEnv) Text(h uint32) *string {
	s, ok := e.w.st.Text(h)
	if !ok && h != 0 {
		return nil
	}
	return &s
}
func (e mlEnv) Log(file, text string) { e.w.hlog.logs = append(e.w.hlog.logs, file+": "+text) }
func (e mlEnv) Print(level int32, text string) {
	e.w.rec(map[string]any{"fn": "print", "level": level, "text": fromLatin1(text)})
}
func (e mlEnv) SendMessage(p *creature.Creature, mode int32, text string) {
	e.w.rec(map[string]any{"fn": "SendMessage", "conn": e.w.byC[p].conn, "mode": mode, "text": fromLatin1(text)})
}
func (e mlEnv) CheckRight(id uint32, right int32) bool {
	e.w.rec(map[string]any{"fn": "CheckRight", "char": id, "right": right})
	for _, s := range e.w.premium {
		if s == fmt.Sprintf("%d:%d", id, right) {
			return true
		}
	}
	return false
}
func (e mlEnv) CountObjects(obj world.Object) int32 {
	if !e.w.firstMode {
		return objectinfo.Info{Store: e.w.st}.CountAll(obj)
	}
	// com GetFirstContainerObject como stub, CountObjects também o chama
	if !e.w.st.Exists(obj) {
		return 0
	}
	k := int32(1)
	if e.w.st.Type(obj).HasFlag(item.FlagContainer) {
		for o := e.FirstContainerObject(obj); o != world.None; o = e.w.st.Next(o) {
			k += e.CountObjects(o)
		}
	}
	return k
}
func (e mlEnv) DepotSize(nr int32, premium bool) int32 {
	e.w.rec(map[string]any{"fn": "GetDepotSize", "nr": nr, "premium": b01(premium)})
	if len(e.w.sizeSq) == 0 {
		return 1
	}
	return popInt(&e.w.sizeSq)
}
func (e mlEnv) DepotNumber(town string) int32 {
	e.w.rec(map[string]any{"fn": "GetDepotNumber", "town": town})
	if nr, ok := mlTowns[town]; ok {
		return nr
	}
	return -1
}
func (e mlEnv) depot(fn string, d *player.Data, nr int32, con world.Object) error {
	var id uint32
	if d != nil {
		id = d.CharacterID
	}
	e.w.rec(map[string]any{"fn": fn, "char": id, "nr": nr, "con": uint32(con)})
	return nil
}
func (e mlEnv) LoadDepot(d *player.Data, nr int32, con world.Object) error {
	return e.depot("LoadDepot", d, nr, con)
}
func (e mlEnv) SaveDepot(d *player.Data, nr int32, con world.Object) error {
	return e.depot("SaveDepot", d, nr, con)
}
func (e mlEnv) SaveObjects(obj world.Object, w stream.Writer, single bool) error {
	return e.w.st.SaveObjects(obj, w, single)
}
func (e mlEnv) IdentifyPlayer(name string, exact, ignoreGM bool) (*creature.Creature, int) {
	e.w.rec(map[string]any{"fn": "IdentifyPlayer", "name": name, "exact": b01(exact), "ignoreGM": b01(ignoreGM)})
	if len(e.w.identSq) == 0 {
		return nil, -1
	}
	v := e.w.identSq[0]
	e.w.identSq = e.w.identSq[1:]
	if mp := e.w.byAddr[uint32(v[1])]; mp != nil {
		return &mp.p.Creature, int(v[0])
	}
	return nil, int(v[0])
}
func (e mlEnv) CharacterID(name string) uint32 {
	e.w.rec(map[string]any{"fn": "GetCharacterID", "name": name})
	return uint32(popInt(&e.w.charSq))
}
func (e mlEnv) LoadCharacterOrder(id uint32) {
	e.w.rec(map[string]any{"fn": "LoadCharacterOrder", "char": id})
}
func (e mlEnv) Thread() int32 { return mlThread }

// mlText sorteia o texto de uma carta: o nome e a cidade, às vezes
// estragados.
func (w *mlWorld) mlText(r *rand.Rand) string {
	name := []string{"Alice", "Bob Stone", "Carla", "Duke", "Zed", "  Alice ", strings.Repeat("n", 29),
		strings.Repeat("n", 30), ""}[r.IntN(9)]
	town := []string{"Thais", "Carlin", "Venore", "Kazordoon", "Edron", " Thais\t", ""}[r.IntN(7)]
	switch r.IntN(12) {
	case 0:
		return name // sem a segunda linha
	case 1:
		return name + "\n" + strings.Repeat("t", 255+r.IntN(3)) // a cidade estoura o buffer
	case 2:
		return strings.Repeat("x", 256) + "\n" + town // o 257º caractere encerra o nome
	case 3:
		return strings.Repeat("x", 255+r.IntN(3)) + town
	case 4:
		return name + "\n" + town + "\nmais texto"
	}
	return name + "\n" + town
}

// mlTextObject põe um objeto de texto do tipo tp em con, com o texto.
func (w *mlWorld) mlTextObject(r *rand.Rand, con world.Object, tp int32) world.Object {
	o := w.append(con, tp)
	s := w.mlText(r)
	h := w.addText(s)
	w.words[h] = s
	w.addText("") // o original lê além do fim de um texto sem a segunda linha: aí ela é vazia
	if r.IntN(15) == 0 {
		h = 0 // sem texto
	}
	w.st.SetAttribute(o, item.InstanceTextString, h)
	w.same("setAttribute", call(w.t, w.emu, "_ZN6Object12setAttributeE17INSTANCEATTRIBUTEm", w.objArg(o),
		int32(item.InstanceTextString), int32(h)))
	return o
}

func (w *mlWorld) addText(s string) uint32 {
	n := w.st.AddText(s)
	o := call(w.t, w.emu, "_Z16AddDynamicStringPc", emuclient.Str(s))
	if o.EAX != n {
		w.t.Fatalf("AddDynamicString: Go %d, original %d", n, o.EAX)
	}
	w.same("AddDynamicString", o)
	return n
}

// mlMailObject sorteia o objeto de SendMail: uma carta, um pacote (com a
// etiqueta, às vezes depois de outros objetos, às vezes sem), outra coisa.
func (w *mlWorld) mlMailObject(r *rand.Rand) world.Object {
	switch r.IntN(10) {
	case 0:
		return world.Object(12345678)
	case 1:
		return w.box(r, boxType)
	case 2, 3, 4, 5:
		con := w.st.MapContainer(32000+int32(r.IntN(64)), 32000+int32(r.IntN(32)), 7)
		return w.mlTextObject(r, con, mlLetter)
	}
	parcel := w.box(r, mlParcel)
	if r.IntN(3) == 0 {
		w.append(parcel, []int32{coinType, 104, mlLetter}[r.IntN(3)])
	}
	if r.IntN(6) != 0 {
		w.mlTextObject(r, parcel, mlLabel)
	}
	if r.IntN(3) == 0 {
		w.fillBox(r, parcel, 1)
	}
	return parcel
}

func (w *mlWorld) mlContainer(r *rand.Rand) world.Object {
	switch r.IntN(12) {
	case 0:
		return world.None
	case 1:
		return world.Object(12345678)
	case 2:
		return w.box(r, coinType)
	}
	return w.box(r, []int32{boxType, chestType}[r.IntN(2)])
}

func (w *mlWorld) qm() {
	ids, ident := map[string]any{}, []any{}
	for _, mp := range w.players {
		ids[fmt.Sprint(mp.p.ID)] = mp.addr
	}
	for _, v := range w.identSq {
		ident = append(ident, []int64{v[0], v[1]})
	}
	seq := func(s []int32) []int32 { return append([]int32{}, s...) }
	if err := w.emu.QMData(map[string]any{"GetCreatureID": ids, "CheckRight": w.premium, "DepotNumber": mlTowns,
		"DepotSizeSeq": seq(w.sizeSq), "IdentifyPlayer": ident, "GetCharacterID": seq(w.charSq),
		"MoveSeq": seq(w.moveSq), "ChangeTypeSeq": seq(w.changeSq),
		"DeleteSeq": seq(w.delSq), "FirstContainerSeq": seq(w.firstSq)}); err != nil {
		w.t.Fatal(err)
	}
}

func (w *mlWorld) mlStep(r *rand.Rand, where string) {
	t := w.t
	env := mlEnv{w}
	fail := func(n int, p int) []int32 {
		var s []int32
		for k := 0; k < n; k++ {
			v := int32(0)
			if r.IntN(p) == 0 {
				v = []int32{4, 10, 31, -1}[r.IntN(4)]
			}
			s = append(s, v)
		}
		return s
	}
	w.moveSq, w.changeSq, w.delSq = fail(2, 4), fail(2, 6), fail(2, 5)
	w.sizeSq = []int32{[]int32{1, 2, 5, 10, 30}[r.IntN(5)]}
	w.firstSq, w.identSq, w.charSq = nil, nil, []int32{0}
	// às vezes um jogador abre (ou fecha) um depot
	for _, mp := range w.players {
		if r.IntN(4) == 0 {
			mp.p.Depot, mp.p.DepotNr, mp.p.DepotSpace = world.None, r.Int32N(3), r.Int32N(10)-2
			if r.IntN(3) != 0 {
				mp.p.Depot = w.box(r, []int32{boxType, chestType}[r.IntN(2)])
			}
			w.writeDepot(mp)
		}
	}
	mp := w.players[r.IntN(len(w.players))]
	id := mp.p.ID
	if r.IntN(12) == 0 {
		id = 0x7777
	}
	nr := r.Int32N(player.NumDepots)
	var o emuclient.Result
	switch k := r.IntN(20); {
	case k < 5:
		con := w.mlContainer(r)
		where += fmt.Sprintf(" LoadDepotBox(%#x, %d, %d)", id, nr, con)
		w.qm()
		o = call(t, w.emu, "_Z12LoadDepotBoxmi6Object", id, nr, w.objArg(con))
		moveuse.LoadDepotBox(id, nr, con, env)
	case k < 9:
		con := w.mlContainer(r)
		w.delSq = nil // um Delete que lança derruba o servidor (throw())
		// CountObjects (cada container da árvore) e depois o laço de Delete
		var count func(o world.Object)
		count = func(o world.Object) {
			if w.st.Exists(o) && w.st.Type(o).HasFlag(item.FlagContainer) {
				w.firstSq = append(w.firstSq, int32(w.st.FirstInContainer(o)))
				for c := w.st.FirstInContainer(o); c != world.None; c = w.st.Next(c) {
					count(c)
				}
			}
		}
		count(con)
		if w.st.Exists(con) && w.st.Type(con).HasFlag(item.FlagContainer) {
			for o := w.st.FirstInContainer(con); o != world.None; o = w.st.Next(o) {
				w.firstSq = append(w.firstSq, int32(o))
			}
		}
		w.firstSq = append(w.firstSq, 0)
		where += fmt.Sprintf(" SaveDepotBox(%#x, %d, %d)", id, nr, con)
		w.qm()
		if err := w.emu.Stub("_Z23GetFirstContainerObject6Object"); err != nil {
			t.Fatal(err)
		}
		o = call(t, w.emu, "_Z12SaveDepotBoxmi6Object", id, nr, w.objArg(con))
		if err := w.emu.Restore("_Z23GetFirstContainerObject6Object"); err != nil {
			t.Fatal(err)
		}
		w.firstMode = true
		moveuse.SaveDepotBox(id, nr, con, env)
		w.firstMode = false
	case k < 17:
		obj := w.mlMailObject(r)
		// IdentifyPlayer acha o jogador do nome (às vezes nenhum)
		for _, q := range w.players {
			if r.IntN(3) == 0 {
				w.identSq = append(w.identSq, [2]int64{0, int64(q.addr)})
				break
			}
		}
		if len(w.identSq) == 0 {
			w.identSq = append(w.identSq, [2]int64{[]int64{-1, -2}[r.IntN(2)], 0})
		}
		if r.IntN(3) != 0 {
			w.charSq = []int32{int32(w.players[r.IntN(len(w.players))].p.ID)}
		}
		where += fmt.Sprintf(" SendMail(%d %q)", obj, w.mlObjText(obj))
		// o Go primeiro: um Change que lança antes do buffer derruba o
		// servidor (throw()); aí a operação não vale
		calls, logs, errs := len(w.calls), len(w.hlog.logs), len(w.log.errors)
		saved := struct {
			id              [][2]int64
			ch, mv, del, cs []int32
		}{w.identSq, w.changeSq, w.moveSq, w.delSq, w.charSq}
		mails := append([]moveuse.DelayedMail{}, w.db.DelayedMails...)
		if terminated := func() (b bool) {
			defer func() {
				if x := recover(); x != nil {
					if !strings.Contains(fmt.Sprint(x), "std::unexpected") {
						panic(x)
					}
					b = true
				}
			}()
			w.identSq, w.changeSq, w.moveSq = append([][2]int64{}, saved.id...), append([]int32{}, saved.ch...),
				append([]int32{}, saved.mv...)
			w.delSq, w.charSq = append([]int32{}, saved.del...), append([]int32{}, saved.cs...)
			w.db.SendMail(obj, env)
			return false
		}(); terminated {
			w.calls, w.hlog.logs, w.log.errors = w.calls[:calls], w.hlog.logs[:logs], w.log.errors[:errs]
			w.db.DelayedMails = mails
			return
		}
		goCalls, goLogs, goErrs := w.calls, w.hlog.logs, w.log.errors
		w.identSq, w.changeSq, w.moveSq, w.delSq, w.charSq = saved.id, saved.ch, saved.mv, saved.del, saved.cs
		w.qm()
		o = call(t, w.emu, "_Z8SendMail6Object", w.objArg(obj))
		w.calls, w.hlog.logs, w.log.errors = goCalls, goLogs, goErrs
	default:
		pd, pa := mp.p.Data, mp.data
		if r.IntN(8) == 0 {
			pd, pa = nil, 0
		}
		where += fmt.Sprintf(" SendMails(%d)", pa)
		w.qm()
		o = call(t, w.emu, "_Z9SendMailsP11TPlayerData", pa)
		w.db.SendMails(pd, env)
	}
	w.mlCompare(where, o)
}

func (w *mlWorld) mlObjText(obj world.Object) string {
	if !w.st.Exists(obj) || !w.st.Type(obj).HasFlag(item.FlagText) {
		return ""
	}
	return w.words[w.st.Attribute(obj, item.InstanceTextString)]
}

// mlCompare confere as chamadas, o Log, os erros, os jogadores (o depot
// aberto e os depots gravados) e a fila de cartas.
func (w *mlWorld) mlCompare(where string, o emuclient.Result) {
	t := w.t
	t.Helper()
	var calls []string
	for _, x := range o.Output {
		if x[0] == "call" {
			var m map[string]any
			if err := json.Unmarshal([]byte(x[1]), &m); err != nil {
				t.Fatal(err)
			}
			calls = append(calls, canon(m))
		}
	}
	if g, e := strings.Join(w.calls, "\n"), strings.Join(calls, "\n"); g != e {
		t.Fatalf("%s: chamadas\nGo:\n%s\noriginal:\n%s", where, g, e)
	}
	w.calls = nil
	w.sameRun(where, nil, o)
	for _, mp := range w.players {
		b := w.read(mp.addr+mlDepot, 12)
		dep, nr, space := world.Object(binary.LittleEndian.Uint32(b)), int32(binary.LittleEndian.Uint32(b[4:])),
			int32(binary.LittleEndian.Uint32(b[8:]))
		if p := mp.p; dep != p.Depot || nr != p.DepotNr || space != p.DepotSpace {
			t.Fatalf("%s: depot de %s Go %d/%d/%d, original %d/%d/%d", where, p.Name, p.Depot, p.DepotNr, p.DepotSpace,
				dep, nr, space)
		}
		got := decodePlayerData(t, w.emu, mp.data)
		d := mp.p.Data
		for k := range d.Depots {
			if (got.Depots[k] == nil) != (d.Depots[k] == nil) || !bytes.Equal(got.Depots[k], d.Depots[k]) {
				t.Fatalf("%s: depot %d de %s Go %x, original %x", where, k, d.Name, d.Depots[k], got.Depots[k])
			}
		}
		if dirty := w.read(mp.data+pdDirty, 1)[0] != 0; dirty != d.Dirty {
			t.Fatalf("%s: Dirty de %s Go %v, original %v", where, d.Name, d.Dirty, dirty)
		}
	}
	if n := int(int32(w.u32("DelayedMails"))); n != len(w.db.DelayedMails) {
		t.Fatalf("%s: cartas Go %d, original %d", where, len(w.db.DelayedMails), n)
	}
	for i, m := range w.db.DelayedMails {
		b := w.read(w.mailAddr(i), 16)
		id, nr := binary.LittleEndian.Uint32(b), int32(binary.LittleEndian.Uint32(b[4:]))
		p, size := binary.LittleEndian.Uint32(b[8:]), int(int32(binary.LittleEndian.Uint32(b[12:])))
		var data []byte
		if p != 0 {
			data = w.read(p, size)
		}
		if id != m.CharacterID || nr != m.DepotNumber || (p == 0) != (m.Data == nil) || !bytes.Equal(data, m.Data) {
			t.Fatalf("%s: carta %d Go %d/%d/%x, original %d/%d/%x", where, i, m.CharacterID, m.DepotNumber, m.Data,
				id, nr, data)
		}
	}
}

func TestMoveUseMailAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 12, 300
	if testing.Short() {
		worlds, ops = 2, 150
	}
	inShards(t, 2, worlds, 9501, 113, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newMlWorld(t, emu, r)
			for i := 0; i < ops; i++ {
				w.mlStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
