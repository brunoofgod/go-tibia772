package differential

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/spell"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Conjurar do magic.c (fatia 8b): CastSpell, RuneSpell, CheckForSpell e
// UseMagicItem, no mundo do apoio de conjurar, com SendResult como stub,
// as runas em branco nas mãos e as falas montadas das fórmulas sorteadas
// (com parâmetros, aspas e lixo).

const csBlankRune = 293

type csWorld struct {
	*sbWorld
	blanks    []world.Object
	runeSpell []int32 // as magias que têm runa
}

func newCsWorld(t *testing.T, emu *emuclient.Client, r *rand.Rand) *csWorld {
	t.Helper()
	w := &csWorld{sbWorld: newSbWorld(t, emu, r)}
	if err := emu.Stub("_Z10SendResultP11TConnection6RESULT"); err != nil {
		t.Fatal(err)
	}
	for k := 0; k < 3; k++ {
		x, y := int32(32001), 32016+int32(k)
		w.putType(w.st.MapContainer(x, y, 7), csBlankRune)
		obj := w.st.FirstObject(x, y, 7)
		for w.st.Next(obj) != world.None {
			obj = w.st.Next(obj)
		}
		w.blanks = append(w.blanks, obj)
	}
	// as runas do despacho: em cada mundo, oito magias (do despacho de
	// UseMagicItem ou não) com os oito tipos de runa do teste
	for nr := 1; nr <= spell.MaxSpell; nr++ {
		w.magic.Spells[nr].RuneGr, w.magic.Spells[nr].RuneNr = 0, 0
		w.write(sbSpellList+uint32(36*nr)+10, []byte{0, 0})
	}
	// as fórmulas com 5 a 7 sílabas: as magias leem os textos 2 a 5, e o
	// original não limpa os que vêm depois da palavra seguinte à última
	for nr := 1; nr <= spell.MaxSpell; nr++ {
		sy := &w.magic.Spells[nr].Syllable
		*sy = [10]byte{byte(1 + r.IntN(5))}
		for i := 1; i < 5+r.IntN(3); i++ {
			sy[i] = []byte{6, 6, byte(7 + r.IntN(8))}[r.IntN(3)]
		}
		w.write(sbSpellList+uint32(36*nr), sy[:])
	}
	dispatch := []int{4, 5, 7, 8, 12, 14, 15, 16, 17, 18, 21, 25, 26, 27, 28, 30, 31, 32, 33, 50, 54, 55, 77, 78, 83, 86,
		91, 6, 40}
	r.Shuffle(len(dispatch), func(i, j int) { dispatch[i], dispatch[j] = dispatch[j], dispatch[i] })
	w.runes = nil
	for k := 0; k < 8; k++ {
		nr, tp := dispatch[k], int32(294+k)
		w.magic.Spells[nr].RuneGr, w.magic.Spells[nr].RuneNr = 0x71, byte(k)
		w.runeSpell = append(w.runeSpell, int32(nr))
		w.write(sbSpellList+uint32(36*nr)+10, []byte{0x71, byte(k)})
		w.cat.SetConversion(0x71, int32(k), tp)
		w.write(newTypes+4*uint32(0x71<<8|k), le32(tp))
		x, y := int32(32002)+int32(k), int32(32019)
		w.putType(w.st.MapContainer(x, y, 7), tp)
		obj := w.st.FirstObject(x, y, 7)
		for w.st.Next(obj) != world.None {
			obj = w.st.Next(obj)
		}
		w.runes = append(w.runes, obj)
	}
	return w
}

// O SendEnv do teste.
func (w *csWorld) SendResult(p *creature.Creature, res result.Result) {
	w.rec(map[string]any{"fn": "SendResult", "conn": w.conn[p], "result": int32(res)})
}

// csTalk monta uma fala: a fórmula de uma magia, com palavras no lugar dos
// parâmetros (às vezes entre aspas), ou lixo.
func (w *csWorld) csTalk(r *rand.Rand) *string {
	if r.IntN(15) == 0 {
		return nil
	}
	s := w.magic.Spells[1+r.IntN(spell.MaxSpell)]
	var words []string
	for _, syl := range s.Syllable {
		if syl == 0 {
			break
		}
		t := spell.SpellSyllable[syl]
		if syl == 6 {
			t = []string{"human", "Someone", "up", `"Some one"`, `""`, `"x`, "3", strings.Repeat("a", 99)}[r.IntN(8)]
		}
		words = append(words, t)
	}
	if len(words) >= 2 && r.IntN(3) != 0 { // as duas primeiras juntas, como o livro mostra
		words = append([]string{words[0] + words[1]}, words[2:]...)
	}
	sep := []string{" ", "  ", "\t"}[r.IntN(3)]
	out := strings.Join(words, sep)
	switch r.IntN(8) {
	case 0:
		out = "xy " + out
	case 1:
		out += " extra"
	case 2:
		out = strings.ToUpper(out)
	}
	return &out
}

func (w *csWorld) csStep(r *rand.Rand, where string) {
	t := w.t
	var onMap []*creature.Creature
	for _, c := range w.registered {
		if w.st.Exists(c.Object) {
			onMap = append(onMap, c)
		}
	}
	if len(onMap) == 0 { // o ataque à distância tirou todas do mapa
		return
	}
	actor := onMap[r.IntN(len(onMap))]
	victim := w.registered[r.IntN(len(w.registered))]
	w.randomAttack(r, actor, victim)
	if !w.st.Exists(actor.Object) {
		return
	}
	w.worldType = []int32{0, 1, 2}[r.IntN(3)]
	if err := w.emu.WriteGlobalU32("WorldType", uint32(w.worldType)); err != nil {
		t.Fatal(err)
	}
	actor.Position.X, actor.Position.Y, actor.Position.Z = 32002+r.Int32N(15), 32002+r.Int32N(15), 7
	actor.Direction = r.Int32N(4)
	for _, right := range []int32{0, 7, 8, 14, 50, 52, 53, 56, 57, 58, 64, 67, 69, 73, 76, 77, 78, 79, 80} {
		w.rights[fmt.Sprintf("%d:%d", actor.ID, right)] = r.IntN(3) != 0
	}
	w.rights[fmt.Sprintf("%d:%d", actor.ID, 69)] = r.IntN(10) == 0
	for nr := 1; nr <= spell.MaxSpell; nr++ {
		w.known[fmt.Sprintf("%d:%d", w.addr[actor], nr)] = r.IntN(2) == 0
	}
	actor.EarliestSpellTime = w.ms + []uint32{0, 0, 0, 500}[r.IntN(4)]
	w.effProf[actor] = uint8(r.IntN(5))
	w.body = map[string]world.Object{}
	for _, pos := range []int32{5, 6} {
		if r.IntN(2) == 0 {
			hand := append(append([]world.Object{}, w.blanks...), w.runes...)
			w.body[fmt.Sprintf("%d:%d", actor.ID, pos)] = hand[r.IntN(len(hand))]
		}
	}
	w.fields(actor)
	w.fields(victim)
	w.writeCombat(actor)
	w.setSkill(actor, 0, 1+r.Int32N(20), 100)                        // o nível
	w.setSkill(actor, 1, r.Int32N(20), 100)                          // o nível mágico
	w.setSkill(actor, 2, []int32{0, 50, 300}[r.IntN(3)], 1000)       // a vida
	w.setSkill(actor, 3, []int32{0, 50, 500, 2000}[r.IntN(4)], 3000) // a mana
	w.setSkill(actor, 22, 100, 200)
	w.pz = map[string]bool{}
	for x := int32(31995); x <= 32025; x++ {
		for y := int32(31995); y <= 32025; y++ {
			w.pz[fmt.Sprintf("%d,%d,7", x, y)] = w.st.IsProtectionZone(x, y, 7)
		}
	}
	w.changeSeq = []int32{[]int32{0, 0, 0, 2}[r.IntN(4)]}
	w.changeTypeSeq = []int32{[]int32{0, 0, 0, 2}[r.IntN(4)], 0}
	w.deleteSeq = []int32{0}
	w.ident = [][2]any{{int32(0), victim}}
	for _, obj := range w.runes {
		if w.st.Type(obj).HasFlag(item.FlagRune) {
			n := uint32(1 + r.IntN(3))
			w.st.SetAttribute(obj, item.InstanceCharges, n)
			w.same("setAttribute", call(t, w.emu, "_ZN6Object12setAttributeE17INSTANCEATTRIBUTEm",
				emuclient.Bytes(le32(int32(obj))), int32(item.InstanceCharges), n))
		}
	}
	w.pushAt()
	id := actor.ID
	if r.IntN(25) == 0 {
		id = 12345
	}
	var o emuclient.Result
	var res result.Result
	switch r.IntN(4) {
	case 0:
		nr := []int32{1, 2, 3, 6, 9, 10, 11, 13, 19, 20, 22, 23, 24, 29, 38, 39, 42, 44, 45, 48, 49, 51, 56, 75, 76, 79, 80,
			81, 82, 84, 85, 87, 88, 89, 90, 92, 93, 94, 95, 0, 4, 96, 200}[r.IntN(43)]
		params := w.sbParams(r)
		where += fmt.Sprintf(" CastSpell(%d, %d, %q)", id, nr, params[2:5])
		o = call(t, w.emu, "_Z9CastSpellmiPA512_c", id, nr, emuclient.Bytes(sbParamBytes(params)))
		res = w.magic.CastSpell(id, nr, &params, w.races, w)
	case 1:
		nr := 1 + r.Int32N(spell.MaxSpell)
		if r.IntN(4) != 0 {
			nr = w.runeSpell[r.IntN(len(w.runeSpell))]
		}
		where += fmt.Sprintf(" RuneSpell(%d, %d, mãos %v)", id, nr, w.body)
		o = call(t, w.emu, "_Z9RuneSpellmi", id, nr)
		res = w.magic.RuneSpell(id, nr, w)
	case 2:
		talk := w.csTalk(r)
		where += fmt.Sprintf(" CheckForSpell(%d, %q)", id, deref(talk))
		var ta any = int32(0)
		if talk != nil {
			ta = emuclient.Str(*talk)
		}
		o = call(t, w.emu, "_Z13CheckForSpellmPc", id, ta)
		g := w.magic.CheckForSpell(id, talk, w.races, w)
		if int32(o.EAX) != g {
			t.Fatalf("%s: Go %d, original %d", where, g, int32(o.EAX))
		}
	default:
		rune := w.runes[r.IntN(len(w.runes))]
		target := w.shTarget(r, actor, victim)
		if r.IntN(10) == 0 {
			target = rune
		}
		where += fmt.Sprintf(" UseMagicItem(%d, %d → %d)", id, rune, target)
		o = call(t, w.emu, "_Z12UseMagicItemm6ObjectS_", id, emuclient.Bytes(le32(int32(rune))), emuclient.Bytes(le32(int32(target))))
		res = w.magic.UseMagicItem(id, rune, target, w.races, w)
	}
	w.sameAt(where, res, o, actor, victim)
	for _, c := range w.registered {
		w.compareSkillList(where+" "+c.Name, c, 0, 1, 2, 3, 4)
	}
}

func TestMagicCastAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 20
	if testing.Short() {
		worlds = 2
	}
	inShards(t, 2, worlds, 501, 502, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newCsWorld(t, emu, r)
			for n := 0; n < 200; n++ {
				w.csStep(r, fmt.Sprintf("mundo %d op %d", k, n))
			}
		}
	})
}
