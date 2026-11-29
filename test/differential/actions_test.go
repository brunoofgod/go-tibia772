package differential

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// As ações de operate.c (fatia 4a): Turn e EditText, no mundo das
// operações sobre os objetos.

type acWorld struct {
	*objWorld
	turnable, writable []world.Object
	texts              map[world.Object]string // o último texto escrito (para repetir)
}

func newAcWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *acWorld {
	t.Helper()
	w := &acWorld{objWorld: newObjWorld(t, emu, r), texts: map[world.Object]string{}}
	for _, fn := range useStubs {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	w.op.Uses = acUses{w}
	w.decorateAc(r)
	return w
}

// decorateAc põe alavancas, vasos, quadros, pergaminhos e cartas: perto
// dos jogadores, no corpo deles, em caixas e longe.
func (w *acWorld) decorateAc(r *rand.Rand) {
	for k := 4 + r.IntN(6); k > 0; k-- {
		c := w.cr[r.IntN(len(w.cr))]
		p := c.Position
		var con world.Object
		switch r.IntN(5) {
		case 0, 1:
			con = w.field(p.X+r.Int32N(3)-1, p.Y+r.Int32N(3)-1, p.Z)
		case 2:
			con = w.field(p.X+r.Int32N(9)-4, p.Y+r.Int32N(9)-4, p.Z)
		case 3:
			if c.Object != world.None && c.Type == creature.TypePlayer {
				con = w.slot(c, 5+r.Int32N(2))
			} else {
				con = w.boxes[r.IntN(len(w.boxes))]
			}
		default:
			con = w.boxes[r.IntN(len(w.boxes))]
		}
		tp := []int32{159, 160, 161, 165, 162, 162, 163, 164, 164, 105, 102, 167, 168, 169, 170, 171, 172, 173, 174, 175,
			176, 177, 178, 179, 180, 181, 106, 166, 101, 100, 117}[r.IntN(31)]
		obj := w.put(con, tp, 0)
		switch tp {
		case 159, 160, 161, 165:
			w.turnable = append(w.turnable, obj)
		default:
			w.writable = append(w.writable, obj)
		}
	}
	w.rescan()
}

func (w *acWorld) someCr(r *rand.Rand) uint32 {
	switch r.IntN(12) {
	case 0:
		return 0
	case 1:
		return 9999
	}
	return w.cr[r.IntN(len(w.cr))].ID
}

func (w *acWorld) someObj(r *rand.Rand, list []world.Object) world.Object {
	if r.IntN(20) == 0 {
		return opNoObject // um objeto que não existe
	}
	if len(list) > 0 && r.IntN(5) != 0 {
		return list[r.IntN(len(list))]
	}
	return w.items[r.IntN(len(w.items))]
}

// useStubs são os usos de moveuse.c (e UseMagicItem de magic.c).
var useStubs = []string{"_Z12UseContainerm6Objecth", "_Z8UseChestm6Object", "_Z18UseLiquidContainerm6ObjectS_", "_Z7UseFoodm6Object",
	"_Z13UseTextObjectm6Object", "_Z12UseAnnouncerm6Object", "_Z12UseMagicItemm6ObjectS_", "_Z10UseKeyDoorm6ObjectS_",
	"_Z11UseNameDoorm6Object", "_Z12UseLevelDoorm6Object", "_Z12UseQuestDoorm6Object", "_Z9UseWeaponm6ObjectS_",
	"_Z15UseChangeObjectm6Object", "_Z9UseObjectm6Object", "_Z10UseObjectsm6ObjectS_"}

// acUses registra os usos como os stubs do original.
type acUses struct{ w *acWorld }

func (u acUses) one(fn string, cr uint32, obj world.Object) result.Result {
	u.w.rec(map[string]any{"fn": fn, "cr": cr, "obj": uint32(obj)})
	return result.NoError
}
func (u acUses) two(fn string, cr uint32, obj, dest world.Object) result.Result {
	u.w.rec(map[string]any{"fn": fn, "cr": cr, "obj": uint32(obj), "dest": uint32(dest)})
	return result.NoError
}
func (u acUses) UseContainer(cr uint32, obj world.Object, info uint8) result.Result {
	u.w.rec(map[string]any{"fn": "UseContainer", "cr": cr, "obj": uint32(obj), "info": info})
	return result.NoError
}
func (u acUses) UseChest(cr uint32, obj world.Object) result.Result {
	return u.one("UseChest", cr, obj)
}
func (u acUses) UseLiquidContainer(cr uint32, obj, dest world.Object) result.Result {
	return u.two("UseLiquidContainer", cr, obj, dest)
}
func (u acUses) UseFood(cr uint32, obj world.Object) result.Result { return u.one("UseFood", cr, obj) }
func (u acUses) UseTextObject(cr uint32, obj world.Object) result.Result {
	return u.one("UseTextObject", cr, obj)
}
func (u acUses) UseAnnouncer(cr uint32, obj world.Object) result.Result {
	return u.one("UseAnnouncer", cr, obj)
}
func (u acUses) UseMagicItem(cr uint32, obj, dest world.Object) result.Result {
	return u.two("UseMagicItem", cr, obj, dest)
}
func (u acUses) UseKeyDoor(cr uint32, obj, dest world.Object) result.Result {
	return u.two("UseKeyDoor", cr, obj, dest)
}
func (u acUses) UseNameDoor(cr uint32, obj world.Object) result.Result {
	return u.one("UseNameDoor", cr, obj)
}
func (u acUses) UseLevelDoor(cr uint32, obj world.Object) result.Result {
	return u.one("UseLevelDoor", cr, obj)
}
func (u acUses) UseQuestDoor(cr uint32, obj world.Object) result.Result {
	return u.one("UseQuestDoor", cr, obj)
}
func (u acUses) UseWeapon(cr uint32, obj, dest world.Object) result.Result {
	return u.two("UseWeapon", cr, obj, dest)
}
func (u acUses) UseChangeObject(cr uint32, obj world.Object) result.Result {
	return u.one("UseChangeObject", cr, obj)
}
func (u acUses) UseObject(cr uint32, obj world.Object) result.Result {
	return u.one("UseObject", cr, obj)
}
func (u acUses) UseObjects(cr uint32, obj, dest world.Object) result.Result { // o stub antigo (das casas) registra assim
	u.w.rec(map[string]any{"fn": "UseObjects", "creature": cr, "obj1": uint32(obj), "obj2": uint32(dest)})
	return result.NoError
}

// sameTexts confere os textos (não só os números) de TextString e Editor.
func (w *acWorld) sameTexts(where string, obj world.Object) {
	st := w.st
	if !st.Exists(obj) {
		return
	}
	for _, a := range []item.InstanceAttribute{item.InstanceTextString, item.InstanceEditor} {
		n := st.Attribute(obj, a)
		w.errs = nil // o erro de atributo sem flag já foi conferido
		if n == 0 {
			continue
		}
		g, _ := st.Text(n)
		o := call(w.t, w.emu, "_Z16GetDynamicStringm", n)
		e := ""
		if o.EAX != 0 {
			raw, err := w.emu.Read(o.EAX, 64)
			if err != nil {
				w.t.Fatal(err)
			}
			e = string(raw)
			if k := strings.IndexByte(e, 0); k >= 0 {
				e = e[:k]
			}
		}
		if g != e {
			w.t.Fatalf("%s: texto %d (%d) Go %q, original %q", where, a, n, g, e)
		}
	}
}

func (w *acWorld) acStep(r *rand.Rand, where string) {
	t, op := w.t, w.op
	var o emuclient.Result
	edited := world.None
	switch r.IntN(11) {
	case 8, 9, 10:
		cr, obj := w.someCr(r), w.someObj(r, w.writable)
		if r.IntN(3) == 0 { // montado: o jogador com o objeto na mão e um alvo longe, em outro andar ou atrás da janela
			c := w.player(r)
			if c == nil || c.Object == world.None {
				return
			}
			p := c.Position
			tp := []int32{180, 173, 177, 181, 182, 168, 166, 175, 176}[r.IntN(9)]
			obj = w.put(w.slot(c, 5+r.Int32N(2)), tp, 0)
			dz := []int32{0, 0, 0, -1, 1}[r.IntN(5)]
			dx := 1 + r.Int32N(4)
			if dx >= 2 && r.IntN(2) == 0 {
				w.put(w.field(p.X+1, p.Y, p.Z), 129, 0) // a janela no caminho
			}
			dest := w.put(w.field(p.X+dx, p.Y, p.Z+dz), []int32{178, 179, 102}[r.IntN(3)], 0)
			info := uint8(r.IntN(16))
			where += fmt.Sprintf(" montado Use(%d, %d, %d, %d)", c.ID, obj, dest, info)
			o = call(t, w.emu, "_Z3Usem6ObjectS_h", c.ID, w.objArg(obj), w.objArg(dest), int(info))
			w.sameRes(where, op.Use(c.ID, obj, dest, info), &o)
			break
		}
		dest := world.None
		switch r.IntN(4) {
		case 0:
			dest = w.someObj(r, w.writable)
		case 1:
			dest = w.items[r.IntN(len(w.items))]
		case 2:
			if c := w.cr[r.IntN(len(w.cr))]; c.Object != world.None {
				dest = c.Object
			}
		}
		info := uint8(r.IntN(16))
		where += fmt.Sprintf(" Use(%d, %d, %d, %d)", cr, obj, dest, info)
		o = call(t, w.emu, "_Z3Usem6ObjectS_h", cr, w.objArg(obj), w.objArg(dest), int(info))
		w.sameRes(where, op.Use(cr, obj, dest, info), &o)
	case 0, 1, 2:
		cr, obj := w.someCr(r), w.someObj(r, w.turnable)
		where += fmt.Sprintf(" Turn(%d, %d)", cr, obj)
		o = call(t, w.emu, "_Z4Turnm6Object", cr, w.objArg(obj))
		res := op.Turn(cr, obj)
		w.sameRes(where, res, &o)
	case 3, 4, 5:
		cr, obj := w.someCr(r), w.someObj(r, w.writable)
		text := ""
		switch k := r.IntN(7); {
		case k == 6:
			text = ""
		case k == 0:
			text = w.texts[obj] // o mesmo texto
		case k < 5:
			s := strings.Repeat("ab ", 9)
			text = s[:r.IntN(len(s)+1)]
		default:
			text = "Ol\xe1, " + fmt.Sprint(r.IntN(1000))
		}
		where += fmt.Sprintf(" EditText(%d, %d, %q)", cr, obj, text)
		o = call(t, w.emu, "_Z8EditTextm6ObjectPc", cr, w.objArg(obj), emuclient.Str(text))
		res := op.EditText(cr, obj, text)
		w.sameRes(where, res, &o)
		if res == 0 {
			w.texts[obj] = text
			edited = obj
		}
	case 6:
		if r.IntN(2) == 0 { // a pilha que vira moedas no campo do jogador (o valor dá a quantidade)
			c := w.player(r)
			if c == nil || c.Object == world.None {
				return
			}
			obj := w.put(w.field(c.Position.X, c.Position.Y, c.Position.Z), 165, 0)
			where += fmt.Sprintf(" pilha Turn(%d, %d)", c.ID, obj)
			o = call(t, w.emu, "_Z4Turnm6Object", c.ID, w.objArg(obj))
			res := op.Turn(c.ID, obj)
			w.sameRes(where, res, &o)
			w.same(where, o)
			w.compareSlots(where)
			w.rescan()
			return
		}
		w.decorateAc(r)
		return
	default:
		w.objRefresh(r)
		w.rescan()
		return
	}
	w.same(where, o)
	if edited != world.None {
		w.sameTexts(where, edited)
	}
	w.compareOp(where)
	w.compareObj(where)
	w.rescan()
}

func TestActionsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 40
	if testing.Short() {
		worlds = 4
	}
	inShards(t, 2, worlds, 361, 362, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newAcWorld(t, emu, r)
			for n := 0; n < 200; n++ {
				w.acStep(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
			w.compareSlots(fmt.Sprintf("mundo %d fim", k))
		}
	})
}
