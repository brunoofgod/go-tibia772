package differential

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/spell"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O apoio de conjurar do magic.c (fatia 8a): SpellFailed, as magias dos
// direitos, TypeOfSpell, FindSpell (as duas), GetSpellString,
// GetMagicItemDescription, GetSpellbook, GetSpellLevel, DeleteRune e
// DrinkPotion, no mundo da administração, com a lista de magias inteira
// (as sílabas, as runas no formato antigo, os comentários, a mana) sorteada
// dos dois lados, e GetPlayer como stub.

const (
	sbSpellList = 0x081c11c0 // SpellList: TSpellList[256], 36 bytes cada
	sbRuneGroup = 0x70       // o grupo antigo das runas do teste
)

type sbWorld struct {
	*adWorld
	players map[uint32]*creature.Creature
	runes   []world.Object
}

func newSbWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *sbWorld {
	t.Helper()
	w := &sbWorld{adWorld: newAdWorld(t, emu, r), players: map[uint32]*creature.Creature{}}
	if err := emu.Stub("_Z9GetPlayerm"); err != nil {
		t.Fatal(err)
	}
	// as conversões: o tipo 0 e as runas do teste
	for _, cv := range [][3]int32{{0, 0, 0}, {sbRuneGroup, 1, 264}, {sbRuneGroup, 2, 290}} {
		w.cat.SetConversion(cv[0], cv[1], cv[2])
		w.write(newTypes+4*uint32(cv[0]<<8|cv[1]), le32(cv[2]))
	}
	comments := []string{"", "", "Light", "Heal Friend", "Magic Rope"}
	for nr := 1; nr <= spell.MaxSpell; nr++ {
		s := &w.magic.Spells[nr]
		n := r.IntN(5)
		if r.IntN(20) == 0 {
			n = 10 // sem fim
		}
		s.Syllable = [10]byte{}
		for i := 0; i < n; i++ {
			switch {
			case i == 0:
				s.Syllable[i] = byte(1 + r.IntN(5))
			case r.IntN(5) == 0:
				s.Syllable[i] = 6
			default:
				s.Syllable[i] = byte(7 + r.IntN(8)) // poucas, para repetir fórmulas
			}
		}
		s.RuneGr, s.RuneNr = 0, 0
		if r.IntN(6) == 0 {
			s.RuneGr, s.RuneNr = sbRuneGroup, byte(1+r.IntN(2))
		}
		s.Comment = comments[r.IntN(len(comments))]
		s.Level = uint16(r.IntN(8))
		s.Mana, s.SoulPoints, s.Amount = r.Int32N(300), r.Int32N(3), r.Int32N(5)
		ca, err := emu.Alloc(len(s.Comment)+1, append([]byte(s.Comment), 0))
		if err != nil {
			t.Fatal(err)
		}
		b := make([]byte, 36)
		copy(b, s.Syllable[:])
		b[10], b[11] = s.RuneGr, s.RuneNr
		binary.LittleEndian.PutUint32(b[12:], ca)
		binary.LittleEndian.PutUint16(b[16:], s.Level)
		binary.LittleEndian.PutUint16(b[18:], s.RuneLevel)
		binary.LittleEndian.PutUint16(b[20:], s.Flags)
		binary.LittleEndian.PutUint32(b[24:], uint32(s.Mana))
		binary.LittleEndian.PutUint32(b[28:], uint32(s.SoulPoints))
		binary.LittleEndian.PutUint32(b[32:], uint32(s.Amount))
		w.write(sbSpellList+uint32(36*nr), b)
	}
	// as runas e os recipientes no chão
	for k, tp := range []int32{264, 290, 290, 287, 287, 263} {
		x, y := int32(32001), 32010+int32(k)
		w.putType(w.st.MapContainer(x, y, 7), tp)
		obj := w.st.FirstObject(x, y, 7)
		for w.st.Next(obj) != world.None {
			obj = w.st.Next(obj)
		}
		w.runes = append(w.runes, obj)
	}
	for _, c := range w.registered {
		if c.Type == creature.TypePlayer {
			w.players[c.ID] = c
		}
	}
	adQM := w.extraQM
	w.extraQM = func() map[string]any {
		m := adQM()
		pl := map[string]any{}
		for id, c := range w.players {
			pl[fmt.Sprint(id)] = w.addr[c]
		}
		m["GetPlayer"] = pl
		return m
	}
	return w
}

// O CastEnv do teste.
func (w *sbWorld) GetPlayer(id uint32) *creature.Creature { return w.players[id] }

// sbSyllables sorteia uma fórmula: a de uma magia, mudada ou não.
func (w *sbWorld) sbSyllables(r *rand.Rand) [10]byte {
	s := w.magic.Spells[1+r.IntN(spell.MaxSpell)].Syllable
	for i := range s {
		if s[i] == 6 && r.IntN(3) != 0 {
			s[i] = byte(7 + r.IntN(30))
		}
	}
	if r.IntN(4) == 0 {
		s[r.IntN(10)] = byte(r.IntN(15))
	}
	return s
}

func (w *sbWorld) sbStep(r *rand.Rand, where string) {
	t := w.t
	var onMap []*creature.Creature
	for _, c := range w.registered {
		if w.st.Exists(c.Object) {
			onMap = append(onMap, c)
		}
	}
	actor := onMap[r.IntN(len(onMap))]
	victim := w.registered[r.IntN(len(w.registered))]
	w.randomAttack(r, actor, victim)
	if !w.st.Exists(actor.Object) {
		return
	}
	actor.Position.X, actor.Position.Y, actor.Position.Z = 32002+r.Int32N(15), 32002+r.Int32N(15), 7
	for _, right := range []int32{7, 8, 14, 34, 50, 51, 52, 53, 56, 57, 58, 73, 76, 77, 78, 79, 80} {
		w.rights[fmt.Sprintf("%d:%d", actor.ID, right)] = r.IntN(3) != 0
	}
	for nr := 1; nr <= spell.MaxSpell; nr++ {
		w.known[fmt.Sprintf("%d:%d", w.addr[actor], nr)] = r.IntN(3) == 0
	}
	w.fields(actor)
	w.fields(victim)
	w.writeCombat(actor)
	w.setSkill(actor, 2, []int32{0, 50, 300}[r.IntN(3)], 1000) // a vida
	w.setSkill(actor, 3, []int32{0, 50, 500, 2000}[r.IntN(4)], 3000)
	w.setSkill(actor, 22, 100, 200)
	w.questSeq = []int32{r.Int32N(10)}
	w.changeSeq = []int32{[]int32{0, 0, 0, 2}[r.IntN(4)]}
	w.deleteSeq = []int32{[]int32{0, 0, 0, 2}[r.IntN(4)]}
	w.ident = [][2]any{{int32(0), victim}}
	for _, obj := range w.runes {
		tp := w.st.Type(obj)
		if tp.HasFlag(item.FlagRune) {
			n := uint32(r.IntN(4))
			w.st.SetAttribute(obj, item.InstanceCharges, n)
			w.same("setAttribute", call(t, w.emu, "_ZN6Object12setAttributeE17INSTANCEATTRIBUTEm",
				emuclient.Bytes(le32(int32(obj))), int32(item.InstanceCharges), n))
		} else if tp.HasFlag(item.FlagLiquidContainer) {
			n := []uint32{0, 10, 11, 10, 11, 3}[r.IntN(6)]
			w.st.SetAttribute(obj, item.InstanceContainerLiquidType, n)
			w.same("setAttribute", call(t, w.emu, "_ZN6Object12setAttributeE17INSTANCEATTRIBUTEm",
				emuclient.Bytes(le32(int32(obj))), int32(item.InstanceContainerLiquidType), n))
		}
	}
	w.pushAt()
	id := actor.ID
	if r.IntN(20) == 0 {
		id = 12345 // ninguém
	}
	obj := w.runes[r.IntN(len(w.runes))]
	if r.IntN(10) == 0 {
		obj = world.Object(9999999)
	}
	ob := emuclient.Bytes(le32(int32(obj)))
	var o emuclient.Result
	var res result.Result
	compareOut := func(k int, g string) {
		e := string(bytes.TrimRight(bytes.SplitN(o.OutBytes(k), []byte{0}, 2)[0], "\x00"))
		if e != g {
			t.Fatalf("%s: texto Go %q, original %q", where, g, e)
		}
	}
	switch r.IntN(12) {
	case 0:
		where += fmt.Sprintf(" SpellFailed(%d)", id)
		o = call(t, w.emu, "_Z11SpellFailedm", id)
		w.magic.SpellFailed(id, w)
	case 1, 2:
		nr := []int32{34, 35, 37, 40, 41, 46, 47, 52, 53, 58, 63, 64, 71, 72, 73, 74, 96, 97, 98, 99, 100, 101, 102, 36, 1}[r.IntN(25)]
		params := w.sbParams(r)
		where += fmt.Sprintf(" CharacterRightSpell(%d, %d, %q)", id, nr, params[2:])
		o = call(t, w.emu, "_Z19CharacterRightSpellmiPA512_c", id, nr, emuclient.Bytes(sbParamBytes(params)))
		res = w.magic.CharacterRightSpell(id, nr, &params, w.races, w)
	case 3:
		nr := []int32{57, 60, 61, 62, 65, 66, 67, 68, 69, 70, 58, 63}[r.IntN(12)]
		params := w.sbParams(r)
		where += fmt.Sprintf(" AccountRightSpell(%d, %d, %q)", id, nr, params[2:])
		o = call(t, w.emu, "_Z17AccountRightSpellmiPA512_c", id, nr, emuclient.Bytes(sbParamBytes(params)))
		res = w.magic.AccountRightSpell(id, nr, &params, w)
	case 4:
		s := pick(r, "al", "ADORI", "exura", "Ut", "om", "a", "", "xy", "utevo lux")
		where += fmt.Sprintf(" TypeOfSpell(%q)", deref(s))
		var sa any = int32(0)
		if s != nil {
			sa = emuclient.Str(*s)
		}
		o = call(t, w.emu, "_Z11TypeOfSpellPc", sa)
		if g := spell.TypeOfSpell(s); int32(o.EAX) != g {
			t.Fatalf("%s: Go %d, original %d", where, g, int32(o.EAX))
		}
	case 5:
		syl := w.sbSyllables(r)
		where += fmt.Sprintf(" FindSpell(%v)", syl)
		o = call(t, w.emu, "_Z9FindSpellPh", emuclient.Bytes(syl[:]))
		if g := w.magic.FindSpell(syl); int32(o.EAX) != g {
			t.Fatalf("%s: Go %d, original %d", where, g, int32(o.EAX))
		}
	case 6:
		where += fmt.Sprintf(" FindSpell(obj %d)", obj)
		o = call(t, w.emu, "_Z9FindSpell6Object", ob)
		if g := w.magic.FindRuneSpell(obj, w); int32(o.EAX) != g {
			t.Fatalf("%s: Go %d, original %d", where, g, int32(o.EAX))
		}
	case 7:
		nr := []int32{0, 256, -1, 1 + r.Int32N(spell.MaxSpell)}[r.IntN(4)]
		where += fmt.Sprintf(" GetSpellString(%d)", nr)
		o = call(t, w.emu, "_Z14GetSpellStringiPc", nr, emuclient.Buf(512))
		compareOut(0, w.magic.SpellString(nr))
	case 8:
		where += fmt.Sprintf(" GetMagicItemDescription(%d)", obj)
		o = call(t, w.emu, "_Z23GetMagicItemDescription6ObjectPcRi", ob, emuclient.Buf(512), emuclient.Out("i32"))
		g, lvl := w.magic.MagicItemDescription(obj, w)
		compareOut(1, g)
		if int32(o.OutInt(2)) != lvl {
			t.Fatalf("%s: nível Go %d, original %d", where, lvl, o.OutInt(2))
		}
	case 9:
		where += fmt.Sprintf(" GetSpellbook(%d)", id)
		o = call(t, w.emu, "_Z12GetSpellbookmPc", id, emuclient.Buf(65536))
		g := w.magic.Spellbook(id, w)
		compareOut(0, g)
	case 10:
		where += fmt.Sprintf(" DeleteRune(%d)", obj)
		o = call(t, w.emu, "_Z10DeleteRune6Object", ob)
		res = w.magic.DeleteRune(obj, w)
	default:
		if r.IntN(2) == 0 {
			nr := []int32{0, 256, 1 + r.Int32N(spell.MaxSpell)}[r.IntN(3)]
			where += fmt.Sprintf(" GetSpellLevel(%d)", nr)
			o = call(t, w.emu, "_Z13GetSpellLeveli", nr)
			if g := w.magic.SpellLevel(nr); int32(o.EAX) != g {
				t.Fatalf("%s: Go %d, original %d", where, g, int32(o.EAX))
			}
		} else {
			where += fmt.Sprintf(" DrinkPotion(%d, %d)", id, obj)
			o = call(t, w.emu, "_Z11DrinkPotionm6Object", id, ob)
			res = w.magic.DrinkPotion(id, obj, w)
		}
	}
	w.sameAt(where, res, o, actor, victim)
	w.compareSkillList(where, actor, 0, 2, 3, 4)
}

// sbParams sorteia os textos 2 a 5 de uma fala de administrador.
func (w *sbWorld) sbParams(r *rand.Rand) spell.SpellParams {
	var p spell.SpellParams
	for k := 2; k < 6; k++ {
		p[k] = []string{"", "1", "50", "human", "up", "fast", "Someone", "spam", "3", "male", "17"}[r.IntN(11)]
	}
	return p
}

// sbParamBytes é o char[11][512] dos textos.
func sbParamBytes(p spell.SpellParams) []byte {
	b := make([]byte, len(p)*512)
	for k, s := range p {
		copy(b[512*k:], s)
	}
	return b
}

func TestMagicSpellbookAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 20
	if testing.Short() {
		worlds = 2
	}
	inShards(t, 2, worlds, 491, 492, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newSbWorld(t, emu, r)
			for n := 0; n < 200; n++ {
				w.sbStep(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
