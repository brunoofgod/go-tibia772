package differential

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/decode"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Os comandos do cliente (receiving.c, fatia 1): as conferências, andar,
// parar, virar, olhar e pedir o campo de novo. O pacote vai num
// TReadBuffer de verdade; a conexão, o mapa, a fila de ações, Look e os
// Send* são stubs que registram, e o teste compara as chamadas, os erros,
// os prints, o retorno e a exceção de leitura.

const (
	rvConnSize = 0x4880
	rvState    = 0x4820
	rvPacket   = 0x2000 // o espaço do pacote no emulador (os relatórios são grandes)
)

type rvWorld struct {
	t      *testing.T
	emu    *emuclient.Client
	log    *sdLog
	cat    *item.Catalog
	conn   uint32
	data   uint32
	player *creature.Creature
	pAddr  uint32
	// o que esta operação sorteou
	hasConn, hasPlayer bool
	state              int32
	pos                [3]int32
	seed               int32
	bounds             [4]int32
	types              int32
	clearRet           []int32
	throws             map[string]*[]int32
	objRet             []int32
	exists             map[uint32]bool
	extra              map[string]any // os dados de outras fatias
}

func newRvWorld(t *testing.T, emu *emuclient.Client) *rvWorld {
	t.Helper()
	for _, fn := range []string{"_Z5printiPcz", "_ZN11TConnection9GetPlayerEv", "_ZN11TConnection11GetPositionERiS0_S0_",
		"_ZN11TConnection9IsVisibleEiii", "_ZN9TCreature9ToDoClearEv", "_ZN9TCreature7ToDoAddER10TToDoEntry",
		"_ZN9TCreature9ToDoStartEv", "_ZN9TCreature9ToDoYieldEv", "_ZN9TCreature8ToDoStopEv",
		"_ZN9TCreature10ToDoRotateEi", "_Z12SendSnapbackP11TConnection", "_Z10SendResultP11TConnection6RESULT",
		"_Z13SendFieldDataP11TConnectioniii", "_Z7IsOnMapiii", "_Z16ObjectTypeExistsi",
		"_Z9GetObjectmiiii10ObjectType", "_ZN6Object6existsEv", "_Z4Lookm6Object", "_ZN10ObjectType9setTypeIDEi"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	w := &rvWorld{t: t, emu: emu, log: &sdLog{}, cat: item.NewCatalog(nil), player: &creature.Creature{ID: 0x40000300}}
	var err error
	if w.conn, err = emu.Alloc(rvConnSize, nil); err != nil {
		t.Fatal(err)
	}
	if w.data, err = emu.Alloc(rvPacket, nil); err != nil {
		t.Fatal(err)
	}
	mem := make([]byte, smCrSize)
	binary.LittleEndian.PutUint32(mem[smCrID:], w.player.ID)
	if w.pAddr, err = emu.Alloc(len(mem), mem); err != nil {
		t.Fatal(err)
	}
	return w
}

// rvEnv é o decode.Env do lado Go: registra as mesmas chamadas que os stubs.
type rvEnv struct{ w *rvWorld }

func (e rvEnv) rec(fn string, args map[string]any) {
	args["fn"] = fn
	e.w.log.calls = append(e.w.log.calls, canon(args))
}
func (e rvEnv) pop(name string) int32 { return popInt(e.w.throws[name]) }

func (e rvEnv) throw(name string) error {
	if code := e.pop(name); code != 0 {
		return result.Result(code)
	}
	return nil
}
func (e rvEnv) Error(text string)              { e.w.log.Error(text) }
func (e rvEnv) Print(level int32, text string) { e.w.log.Print(level, text) }
func (e rvEnv) State(decode.Conn) int32        { return e.w.state }
func (e rvEnv) Player(decode.Conn) *creature.Creature {
	if e.w.hasPlayer {
		return e.w.player
	}
	return nil
}
func (e rvEnv) Position(decode.Conn) (int32, int32, int32) { return e.w.pos[0], e.w.pos[1], e.w.pos[2] }
func (e rvEnv) IsVisible(_ decode.Conn, x, y, z int32) bool {
	e.rec("IsVisible", map[string]any{"conn": e.w.conn, "x": x, "y": y, "z": z})
	return (int64(e.w.conn)+31*int64(x)+17*int64(y)+7*int64(z)+int64(e.w.seed))%4 != 0
}
func (e rvEnv) IsOnMap(x, y, z int32) bool {
	b := e.w.bounds
	return b[0] <= x && x <= b[2] && b[1] <= y && y <= b[3] && 0 <= z && z <= 15
}
func (e rvEnv) ObjectTypeExists(t int32) bool { return 0 <= t && t < e.w.types }
func (e rvEnv) ToDoClear(*creature.Creature) (bool, error) {
	e.rec("ToDoClear", map[string]any{"cr": e.w.pAddr})
	if err := e.throw("ToDoClear"); err != nil {
		return false, err
	}
	return popInt(&e.w.clearRet)&1 != 0, nil
}
func (e rvEnv) ToDoAdd(_ *creature.Creature, en creature.ToDoEntry) error {
	e.rec("ToDoAdd", map[string]any{"cr": e.w.pAddr, "code": int32(en.Code), "d0": int32(en.Data[0]),
		"d1": int32(en.Data[1]), "d2": int32(en.Data[2])})
	return e.throw("ToDoAdd")
}
func (e rvEnv) ToDoStart(*creature.Creature) error {
	e.rec("ToDoStart", map[string]any{"cr": e.w.pAddr})
	return e.throw("ToDoStart")
}
func (e rvEnv) ToDoYield(*creature.Creature) { e.rec("ToDoYield", map[string]any{"cr": e.w.pAddr}) }
func (e rvEnv) ToDoStop(*creature.Creature)  { e.rec("ToDoStop", map[string]any{"cr": e.w.pAddr}) }
func (e rvEnv) ToDoRotate(_ *creature.Creature, dir int32) error {
	e.rec("ToDoRotate", map[string]any{"cr": e.w.pAddr, "dir": dir})
	return e.throw("ToDoRotate")
}
func (e rvEnv) SendSnapback(decode.Conn) { e.rec("SendSnapback", map[string]any{"conn": e.w.conn}) }
func (e rvEnv) SendResult(_ decode.Conn, r result.Result) {
	e.rec("SendResult", map[string]any{"conn": e.w.conn, "result": int32(r)})
}
func (e rvEnv) SendFieldData(_ decode.Conn, x, y, z int32) {
	e.rec("SendFieldData", map[string]any{"conn": e.w.conn, "x": x, "y": y, "z": z})
}
func (e rvEnv) GetObject(id uint32, x, y, z, rnum int32, t item.ObjectType) world.Object {
	e.rec("GetObject", map[string]any{"cr": id, "x": x, "y": y, "z": z, "rnum": rnum, "type": t.ID()})
	return world.Object(popInt(&e.w.objRet))
}
func (e rvEnv) ObjectExists(obj world.Object) bool { return e.w.exists[uint32(obj)] }
func (e rvEnv) Look(id uint32, obj world.Object) error {
	e.rec("Look", map[string]any{"cr": id, "obj": uint32(obj)})
	return e.throw("Look")
}
func (e rvEnv) ObjectType(t int32) item.ObjectType { return e.w.cat.Type(t) }

// rvPrepare sorteia a conexão, o jogador, a posição, o mapa e o que os
// stubs devolvem e lançam, e os escreve no emulador.
func (w *rvWorld) rvPrepare(r *rand.Rand) {
	w.hasConn, w.hasPlayer = r.IntN(12) != 0, r.IntN(8) != 0
	w.state = []int32{2, 3, 4, 4, 4, 4, 5, 6, 7}[r.IntN(9)]
	w.pos = [3]int32{32000 + r.Int32N(40), 32000 + r.Int32N(40), r.Int32N(16)}
	w.seed = r.Int32N(4)
	w.bounds = [4]int32{32000 + r.Int32N(10), 32000 + r.Int32N(10), 32020 + r.Int32N(30), 32020 + r.Int32N(30)}
	w.types = []int32{0, 100, 5000}[r.IntN(3)]
	seq := func(p int) []int32 {
		var s []int32
		for k := 0; k < 12; k++ {
			v := int32(0)
			if r.IntN(p) == 0 {
				v = 1 + r.Int32N(61)
			}
			s = append(s, v)
		}
		return s
	}
	w.throws = map[string]*[]int32{}
	for _, n := range []string{"ToDoClear", "ToDoAdd", "ToDoStart", "ToDoRotate", "Look"} {
		s := seq([]int{6, 20, 1000}[r.IntN(3)])
		w.throws[n] = &s
	}
	w.clearRet = nil
	for k := 0; k < 4; k++ {
		w.clearRet = append(w.clearRet, r.Int32N(2))
	}
	w.objRet, w.exists = nil, map[uint32]bool{}
	var exists []uint32
	for k := 0; k < 4; k++ {
		o := uint32(1000 + r.IntN(20))
		w.objRet = append(w.objRet, int32(o))
		if r.IntN(3) != 0 {
			w.exists[o], exists = true, append(exists, o)
		}
	}
	player := uint32(0)
	if w.hasPlayer {
		player = w.pAddr
	}
	q := map[string]any{"ConnPlayer": map[string]any{fmt.Sprint(w.conn): player},
		"ConnPosition": map[string]any{fmt.Sprint(w.conn): w.pos[:]}, "VisibleSeed": w.seed,
		"OnMapBounds": w.bounds[:], "ObjectTypes": w.types, "ToDoClearRet": append([]int32{}, w.clearRet...),
		"GetObjectRet": append([]int32{}, w.objRet...), "ObjectExists": exists}
	for n, s := range w.throws {
		q[n+"Seq"] = append([]int32{}, *s...)
	}
	for k, v := range w.extra {
		q[k] = v
	}
	if err := w.emu.QMData(q); err != nil {
		w.t.Fatal(err)
	}
	st := make([]byte, 4)
	binary.LittleEndian.PutUint32(st, uint32(w.state))
	if err := w.emu.Write(w.conn+rvState, st); err != nil {
		w.t.Fatal(err)
	}
}

// rvPacketBytes sorteia um pacote: as coordenadas (às vezes as especiais),
// o caminho, às vezes cortado.
func (w *rvWorld) rvPacketBytes(r *rand.Rand, path bool) []byte {
	var b []byte
	if path {
		n := []int{0, 1, 3, 10, 255}[r.IntN(5)]
		b = append(b, byte(n))
		for k := 0; k < min(n, 100); k++ {
			b = append(b, byte(r.IntN(11)))
		}
	} else {
		x := uint16(32000 + r.IntN(60))
		y := uint16(32000 + r.IntN(60))
		if r.IntN(3) == 0 {
			x, y = 0xffff, []uint16{0, 1, 5, 10, 11, 40, 63, 64, 70, 79, 80, 300}[r.IntN(12)]
		}
		b = binary.LittleEndian.AppendUint16(b, x)
		b = binary.LittleEndian.AppendUint16(b, y)
		b = append(b, byte([]int{0, 7, 15, 16, 200}[r.IntN(5)]))
	}
	if r.IntN(8) == 0 && len(b) > 0 {
		b = b[:r.IntN(len(b))]
	}
	return b
}

func (w *rvWorld) rvStep(r *rand.Rand, where string) {
	t := w.t
	w.rvPrepare(r)
	env := rvEnv{w}
	m := decode.Commands{Env: env}
	var c decode.Conn = w.conn
	conn := w.conn
	if !w.hasConn {
		c, conn = nil, 0
	}
	newRB := func(path bool) (*stream.ReadBuffer, uint32) {
		b := w.rvPacketBytes(r, path)
		if err := w.emu.Write(w.data, append(b, make([]byte, 4)...)); err != nil {
			t.Fatal(err)
		}
		obj := newEmuObject(t, w.emu, "_ZN11TReadBufferC1EPhi", w.data, len(b))
		return stream.NewReadBuffer(b), obj.addr
	}
	var o emuclient.Result
	var goRet int64 = -1
	var goErr error
	retBool := false
	switch k := r.IntN(11); k {
	case 0:
		cmd := uint16([]int{10, 11, 0x14, 0x1e, 0xe6, 0xe8, 0x64, 0x8c, 0}[r.IntN(9)])
		where += fmt.Sprintf(" CommandAllowed(%d, state %d)", cmd, w.state)
		o = call(t, w.emu, "_Z14CommandAllowedP11TConnectiont", conn, int(cmd))
		goRet, retBool = int64(b01(m.CommandAllowed(c, cmd))), true
	case 1:
		x := []int32{0xffff, 32005, 32030, 0}[r.IntN(4)]
		y := []int32{0, 1, 10, 11, 63, 64, 79, 80, 32010, -1}[r.IntN(10)]
		z, flag := r.Int32N(17), r.IntN(2) == 0
		where += fmt.Sprintf(" CheckSpecialCoordinates(%d, %d, %d, %v)", x, y, z, flag)
		o = call(t, w.emu, "_Z23CheckSpecialCoordinatesiiiib", 77, x, y, z, b01(flag))
		goRet, retBool = int64(b01(m.CheckSpecialCoordinates(77, x, y, z, flag))), true
	case 2:
		x, y, z := 32000+r.Int32N(40), 32000+r.Int32N(40), r.Int32N(16)
		where += fmt.Sprintf(" CheckVisibility(%d, %d, %d)", x, y, z)
		o = call(t, w.emu, "_Z15CheckVisibilityiP11TConnectioniii", 88, conn, x, y, z)
		goRet, retBool = int64(b01(m.CheckVisibility(88, c, x, y, z))), true
	case 3:
		tp := []int32{-1, 0, 99, 100, 4999, 5000}[r.IntN(6)]
		where += fmt.Sprintf(" CheckObjectType(%d)", tp)
		o = call(t, w.emu, "_Z15CheckObjectTypeii", 99, tp)
		goRet, retBool = int64(b01(m.CheckObjectType(99, tp))), true
	case 4:
		tp := uint16([]int{0, 1, 99, 100, 4999, 5000, 65535}[r.IntN(7)])
		where += fmt.Sprintf(" GetObjectType(%d)", tp)
		o = call(t, w.emu, "_Z13GetObjectTypet", emuclient.Out("u32"), int(tp))
		got := m.GetObjectType(tp)
		if int32(o.OutInt(0)) != got.ID() {
			t.Fatalf("%s: tipo Go %d, original %d", where, got.ID(), o.OutInt(0))
		}
	case 5:
		dx, dy := r.Int32N(3)-1, r.Int32N(3)-1
		where += fmt.Sprintf(" CGoDirection(%d, %d)", dx, dy)
		o = call(t, w.emu, "_Z12CGoDirectionP11TConnectionii", conn, dx, dy)
		goErr = m.CGoDirection(c, dx, dy)
	case 6:
		rb, addr := newRB(true)
		where += " CGoPath"
		o = call(t, w.emu, "_Z7CGoPathP11TConnectionR11TReadBuffer", conn, addr)
		goErr = m.CGoPath(c, rb)
	case 7:
		where += " CStop"
		o = call(t, w.emu, "_Z5CStopP11TConnection", conn)
		m.CStop(c)
	case 8:
		dir := []int32{-1, 0, 1, 2, 3, 4}[r.IntN(6)]
		where += fmt.Sprintf(" CRotate(%d)", dir)
		o = call(t, w.emu, "_Z7CRotateP11TConnectioni", conn, dir)
		goErr = m.CRotate(c, dir)
	case 9:
		rb, addr := newRB(false)
		where += " CLookAtPoint"
		o = call(t, w.emu, "_Z12CLookAtPointP11TConnectionR11TReadBuffer", conn, addr)
		goErr = m.CLookAtPoint(c, rb)
	default:
		rb, addr := newRB(false)
		where += " CRefreshField"
		o = call(t, w.emu, "_Z13CRefreshFieldP11TConnectionR11TReadBuffer", conn, addr)
		goErr = m.CRefreshField(c, rb)
	}
	w.rvCompare(where, o, goRet, retBool, goErr)
}

func (w *rvWorld) rvCompare(where string, o emuclient.Result, goRet int64, retBool bool, goErr error) {
	t := w.t
	t.Helper()
	if o.Exit != nil {
		t.Fatalf("%s: o original saiu %v", where, o.Exit)
	}
	thrown, gerr := o.ThrownText(), ""
	if goErr != nil {
		gerr = goErr.Error()
	}
	if o.Thrown != nil && thrown == "" {
		t.Fatalf("%s: o original lançou %v", where, o.Thrown)
	}
	if thrown != gerr {
		t.Fatalf("%s: exceção Go %q, original %q", where, gerr, thrown)
	}
	var calls []string
	for _, x := range o.Output {
		if x[0] == "call" {
			var mm map[string]any
			if err := json.Unmarshal([]byte(x[1]), &mm); err != nil {
				t.Fatal(err)
			}
			calls = append(calls, canon(mm))
		}
	}
	if g, e := strings.Join(w.log.calls, "\n"), strings.Join(calls, "\n"); g != e {
		t.Fatalf("%s: chamadas\nGo:\n%s\noriginal:\n%s", where, g, e)
	}
	if strings.Join(o.Errors(), "") != strings.Join(w.log.errs, "") {
		t.Fatalf("%s: erros Go %q, original %q", where, w.log.errs, o.Errors())
	}
	w.log.calls, w.log.errs = nil, nil
	if retBool && int64(o.EAX&0xff) != goRet {
		t.Fatalf("%s: retorno Go %d, original %d", where, goRet, o.EAX&0xff)
	}
}

func TestReceivingCommandsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 4, 1500
	if testing.Short() {
		worlds, ops = 2, 150
	}
	inShards(t, 2, worlds, 10901, 173, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		w := newRvWorld(t, emu)
		for k := lo; k < hi; k++ {
			for i := 0; i < ops; i++ {
				w.rvStep(r, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
