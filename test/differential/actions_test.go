package differential

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/application/itemaction"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// As ações de operate.c (fatia 4a): Turn e EditText, no mundo das
// operações sobre os objetos.

const (
	acSex        = 0x27c // TPlayer::Sex
	acProfession = 0x316 // TPlayer::Profession
	acGuild      = 0x320 // TPlayer::Guild, Rank, Title
	acRank       = 0x33f
	acTitle      = 0x35e
	acRights     = 909 // TPlayer::Rights
)

type acWorld struct {
	*objWorld
	lk                      *itemaction.Looker
	lookables, edited       []world.Object
	houseIDs                []uint16
	houseNames, houseOwners []any // string ou nil (NULL)
	magic                   [][]any
	turnable, writable      []world.Object
	texts                   map[world.Object]string // o último texto escrito (para repetir)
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
	for _, fn := range []string{"_Z10GetHouseIDiii", "_Z12GetHouseNamet", "_Z13GetHouseOwnert", "_Z23GetMagicItemDescription6ObjectPcRi"} {
		if err := emu.Stub(fn); err != nil {
			t.Fatal(err)
		}
	}
	w.lk = &itemaction.Looker{Op: w.op, Houses: acHouses{w}, CheckRight: w.info.CheckRight,
		MagicItemDescription: func(obj world.Object) (string, int32) {
			w.rec(map[string]any{"fn": "GetMagicItemDescription", "obj": uint32(obj)})
			x := []any{"", int32(0)}
			if len(w.magic) > 0 {
				x, w.magic = w.magic[0], w.magic[1:]
			}
			return x[0].(string), x[1].(int32)
		}}
	guilds := []string{"", "", "Os Bravos", "Ordem da Lámina"}
	for _, c := range w.cr {
		p := w.pl[c]
		if p == nil {
			continue
		}
		a := w.addr[c]
		p.Sex = 1 + r.Int32N(2)
		p.Profession = []uint8{0, 1, 2, 3, 4, 11, 12}[r.IntN(7)]
		p.Guild = guilds[r.IntN(len(guilds))]
		p.Rank, p.Title = "", ""
		if p.Guild != "" {
			p.Rank = []string{"", "Leader", "Vice"}[r.IntN(3)]
			p.Title = []string{"", "the Brave"}[r.IntN(2)]
		}
		w.write(a+acSex, le32(p.Sex))
		w.write(a+acProfession, []byte{p.Profession})
		for off, v := range map[uint32]string{acGuild: p.Guild, acRank: p.Rank, acTitle: p.Title} {
			b := make([]byte, 31)
			copy(b, v)
			w.write(a+off, b)
		}
		if r.IntN(2) == 0 { // o nível (Skills[0]): sem ele, o Look diz nível 1
			sk := &skill.Skill{Act: 1 + r.Int32N(120)}
			if c.Skills == nil {
				c.Skills = &skill.Base{}
			}
			c.Skills.Skills[skill.NrLevel] = sk
			mem := make([]byte, chkSkill)
			copy(mem[chkSkAct:], le32(sk.Act))
			sa, err := emu.Alloc(chkSkill, mem)
			if err != nil {
				t.Fatal(err)
			}
			w.write(a+4, le32(int32(sa)))
		}
		rights := w.rights[c]
		rights[0] |= byte(r.IntN(2))      // a conta premium (direito 0)
		rights[9] |= byte(r.IntN(2)) << 3 // ver os números das portas (direito 75)
		w.write(a+acRights, rights[:])
	}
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
			176, 177, 178, 179, 180, 181, 106, 166, 101, 100, 117, 183, 184, 185, 186, 187, 188, 189, 190, 191, 192, 193, 194,
			195, 196, 197, 198, 107, 103, 114}[r.IntN(50)]
		obj := w.put(con, tp, 0)
		switch tp {
		case 197, 184:
			w.setAmount(obj, 1+r.Uint32N(5))
		case 191:
			w.setAttr(obj, item.InstanceRemainingUses, 1+r.Uint32N(2))
		case 190:
			w.setAttr(obj, item.InstanceSavedExpireTime, []uint32{0, 30, 60, 61, 3600}[r.IntN(5)])
		case 188:
			w.setAttr(obj, item.InstanceDoorLevel, r.Uint32N(100))
		case 193:
			if r.IntN(2) == 0 { // quem dorme na cama
				name := []string{"Ana", "Bob"}[r.IntN(2)]
				o := call(w.t, w.emu, "_Z16AddDynamicStringPc", emuclient.Str(name))
				if n := w.st.AddText(name); n != o.EAX {
					w.t.Fatalf("AddDynamicString: Go %d, original %d", n, o.EAX)
				}
				w.same("AddDynamicString", o)
				w.setAttr(obj, item.InstanceTextString, o.EAX)
			}
		case 187:
			w.setAttr(obj, item.InstanceKeyholeNumber, r.Uint32N(2000))
		case 166:
			w.setAttr(obj, item.InstanceKeyNumber, r.Uint32N(2000))
		}
		w.lookables = append(w.lookables, obj)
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

// setAttr muda um atributo de instância nos dois lados.
func (w *acWorld) setAttr(obj world.Object, a item.InstanceAttribute, v uint32) {
	o := call(w.t, w.emu, "_Z12ChangeObject6Object17INSTANCEATTRIBUTEm", w.objArg(obj), int(a), v)
	w.st.ChangeAttribute(obj, a, v)
	w.same("ChangeObject", o)
}

// acHouses responde como os stubs das casas.
type acHouses struct{ w *acWorld }

func (h acHouses) HouseID(x, y, z int32) uint16 {
	h.w.rec(map[string]any{"fn": "GetHouseID", "x": x, "y": y, "z": z})
	if len(h.w.houseIDs) == 0 {
		return 0
	}
	id := h.w.houseIDs[0]
	h.w.houseIDs = h.w.houseIDs[1:]
	return id
}
func (h acHouses) text(fn string, id uint16, list *[]any) (string, bool) {
	h.w.rec(map[string]any{"fn": fn, "id": id})
	if len(*list) == 0 {
		return "", false
	}
	x := (*list)[0]
	*list = (*list)[1:]
	if x == nil {
		return "", false
	}
	return x.(string), true
}
func (h acHouses) Name(id uint16) (string, bool) { return h.text("GetHouseName", id, &h.w.houseNames) }
func (h acHouses) OwnerName(id uint16) (string, bool) {
	return h.text("GetHouseOwner", id, &h.w.houseOwners)
}

// look sorteia o que os stubs respondem e olha.
func (w *acWorld) look(r *rand.Rand, where string) (string, emuclient.Result, result.Result) {
	cr := w.someCr(r)
	if r.IntN(4) != 0 {
		if c := w.player(r); c != nil {
			cr = c.ID
		}
	}
	var obj world.Object
	if c := w.player(r); c != nil && c.Object != world.None && r.IntN(3) == 0 { // um tipo especial ao lado do jogador
		p := c.Position
		tp := []int32{107, 168, 198, 199, 197, 184, 193, 194, 195, 191, 189, 190, 192, 183, 185, 186, 196, 188, 187, 170,
			175, 176, 180, 106}[r.IntN(24)]
		obj = w.put(w.field(p.X+r.Int32N(3)-1, p.Y+r.Int32N(3)-1, p.Z), tp, 0)
		switch tp {
		case 168:
			w.setAttr(obj, item.InstanceContainerLiquidType, r.Uint32N(3))
		case 107:
			w.setAttr(obj, item.InstancePoolLiquidType, r.Uint32N(3))
		case 197, 184:
			w.setAmount(obj, 1+r.Uint32N(5))
		}
		w.rescan()
		cr = c.ID
		where += fmt.Sprintf(" ao lado, tipo %d", tp)
	}
	switch k := r.IntN(6); {
	case obj != world.None:
	case k == 0:
		obj = w.cobs[r.IntN(len(w.cobs))]
	case k == 1:
		obj = w.grounds[r.IntN(len(w.grounds))]
	case k == 2:
		obj = w.ghost // um objeto de criatura sem criatura
		if len(w.edited) > 0 && r.IntN(3) != 0 {
			obj = w.edited[r.IntN(len(w.edited))] // o que acabou de ser escrito
		}
	default:
		obj = w.someObj(r, w.lookables)
	}
	w.houseIDs = []uint16{[]uint16{0, 1, 7}[r.IntN(3)]}
	w.houseNames = []any{[]any{"Casa do Lago", nil}[min(r.IntN(6), 1)]}
	w.houseOwners = []any{[]any{"Ana", "", nil}[r.IntN(3)]}
	w.magic = [][]any{{[]string{"exura", "adori vita vis"}[r.IntN(2)], []int32{0, 0, 3, 15}[r.IntN(4)]}}
	ids := []any{}
	for _, id := range w.houseIDs {
		ids = append(ids, id)
	}
	magic := []any{}
	for _, m := range w.magic {
		magic = append(magic, []any{m[0], m[1]})
	}
	w.extraQM = map[string]any{"GetHouseID": ids, "GetHouseName": append([]any{}, w.houseNames...),
		"GetHouseOwner": append([]any{}, w.houseOwners...), "MagicItemDescription": magic}
	w.pushOpQM()
	where += fmt.Sprintf(" Look(%d, %d)", cr, obj)
	o := call(w.t, w.emu, "_Z4Lookm6Object", cr, w.objArg(obj))
	return where, o, w.lk.Look(cr, obj)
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
	switch r.IntN(14) {
	case 11, 12, 13:
		var res result.Result
		where, o, res = w.look(r, where)
		w.sameRes(where, res, &o)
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
			w.edited = append(w.edited, obj)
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
