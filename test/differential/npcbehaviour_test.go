package differential

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/npc"
	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O banco de comportamento dos NPCs (crnonpl.c, fatia 1): blocos
// Behaviour = { … } sorteados (as condições, as ações, as expressões, às
// vezes com um token estragado), compilados nos dois lados; compara a
// exceção ou as regras inteiras, com as árvores das expressões.

const (
	bdbSize       = 0x8c // TBehaviourDatabase
	bdbData       = 0x84 // o vetor de TBehaviour (o ponteiro dos elementos)
	bdbCount      = 0x88 // Behaviours
	bhSize        = 0x6c // TBehaviour
	bhConds       = 0x2c // o vetor de TCondition
	bhActions     = 0x60 // o vetor de TAction
	bhCondCount   = 0x64
	bhActionCount = 0x68
	condSize      = 0x14
	actionSize    = 0x18
)

// bdbCase sorteia um identificador com as maiúsculas misturadas (o léxico
// os põe em minúsculas).
func bdbCase(r *rand.Rand, s string) string {
	b := []byte(s)
	for i := range b {
		if r.IntN(3) == 0 && b[i] >= 'a' && b[i] <= 'z' {
			b[i] -= 'a' - 'A'
		}
	}
	return string(b)
}

// bdbValue sorteia um valor (às vezes uma função com termos dentro).
func bdbValue(r *rand.Rand, depth int) string {
	k := r.IntN(22)
	if depth > 2 && k >= 14 {
		k = r.IntN(14)
	}
	switch k {
	case 0, 1, 2:
		return fmt.Sprint(r.IntN(2000))
	case 3:
		return fmt.Sprintf("%%%d", 1+r.IntN(3))
	case 4, 5, 6, 7, 8, 9, 10, 11, 12, 13:
		return bdbCase(r, []string{"topic", "price", "amount", "level", "maglevel", "hp", "burning", "poison",
			"countmoney", "type", "data", "topic", "price", "amount"}[k])
	case 14, 15:
		return bdbCase(r, "count") + "(" + bdbTerm(r, depth+1) + ")"
	case 16:
		return bdbCase(r, "spellknown") + "(" + bdbTerm(r, depth+1) + ")"
	case 17:
		return bdbCase(r, "spelllevel") + "(" + bdbTerm(r, depth+1) + ")"
	case 18, 19:
		return bdbCase(r, "random") + "(" + bdbTerm(r, depth+1) + "," + bdbTerm(r, depth+1) + ")"
	default:
		return bdbCase(r, "questvalue") + "(" + bdbTerm(r, depth+1) + ")"
	}
}

// bdbTerm sorteia uma expressão com +, - e *.
func bdbTerm(r *rand.Rand, depth int) string {
	s := bdbValue(r, depth)
	for i := r.IntN(4); i > 0 && depth < 3; i-- {
		// com espaços: 5-3 seria uma sequência de bytes, e a-5 um número negativo
		s += []string{" + ", " - ", " * ", " *", "* "}[r.IntN(5)] + bdbValue(r, depth)
	}
	return s
}

func bdbCondition(r *rand.Rand) string {
	switch r.IntN(10) {
	case 0, 1:
		return fmt.Sprintf("%q", []string{"hi", "hello$", "bye", "name", "job", "yes", "no", "trade"}[r.IntN(8)])
	case 2, 3:
		return bdbCase(r, []string{"address", "busy", "vanish", "male", "female", "knight", "paladin", "sorcerer",
			"druid", "premium", "promoted", "pzblock", "nonpvp", "pvpenforced"}[r.IntN(14)])
	case 4:
		return "!"
	case 5:
		return fmt.Sprintf("%%%d", 1+r.IntN(3))
	default:
		left := bdbTerm(r, 0)
		for strings.HasPrefix(left, "%") && r.IntN(8) != 0 { // %n no começo é a condição do número
			left = bdbTerm(r, 0)
		}
		return left + []string{" < ", " > ", " = ", "<=", " >= ", " <> ", "=", ">"}[r.IntN(8)] + bdbTerm(r, 0)
	}
}

func bdbAction(r *rand.Rand, first bool) string {
	t := func() string { return bdbTerm(r, 1) }
	switch r.IntN(24) {
	case 0, 1, 2:
		return fmt.Sprintf("%q", []string{"Hello, %N!", "Bye.", "%P gold?", "Ok."}[r.IntN(4)])
	case 3, 4:
		return bdbCase(r, []string{"topic", "price", "amount", "type", "data", "hp"}[r.IntN(6)]) + "=" + t()
	case 5:
		return bdbCase(r, []string{"burning", "poison", "setquestvalue"}[r.IntN(3)]) + "(" + t() + "," + t() + ")"
	case 6, 7:
		return bdbCase(r, []string{"effectme", "effectopp", "profession", "teachspell", "summon", "create",
			"delete"}[r.IntN(7)]) + "(" + t() + ")"
	case 8, 9:
		return bdbCase(r, []string{"createmoney", "deletemoney", "queue", "idle", "nop"}[r.IntN(5)])
	case 10:
		return bdbCase(r, []string{"teleport", "startposition"}[r.IntN(2)]) + "(" + t() + "," + t() + "," + t() + ")"
	case 11:
		if first && r.IntN(8) != 0 { // na primeira regra, "no previous pattern"
			return "Idle"
		}
		return "*"
	default:
		return fmt.Sprintf("%q", "Text")
	}
}

// bdbScript sorteia um bloco; às vezes estraga um token.
func bdbScript(r *rand.Rand) string {
	var b strings.Builder
	b.WriteString("{\n")
	for i, n := 0, r.IntN(12); i < n; i++ {
		var conds, acts []string
		if r.IntN(10) != 0 {
			for j := 1 + r.IntN(4); j > 0; j-- {
				conds = append(conds, bdbCondition(r))
			}
		}
		for j := 1 + r.IntN(4); j > 0; j-- {
			acts = append(acts, bdbAction(r, i == 0))
		}
		fmt.Fprintf(&b, "%s -> %s\n", strings.Join(conds, ","), strings.Join(acts, ", "))
	}
	b.WriteString("}\n")
	s := b.String()
	if r.IntN(3) == 0 && len(s) > 4 { // um token estragado num lugar qualquer
		i := 1 + r.IntN(len(s)-2)
		bad := []string{"(", ")", ",", "->", "=", "<", "[1,2,3]", "1-2-3", "foo", `"x"`, "*", "!", "%", "%7", "%0",
			"-", "Count", "Random(1)", "Topic", "}", "{", "#\n", "\n->"}[r.IntN(23)]
		switch r.IntN(3) {
		case 0:
			s = s[:i] + " " + bad + " " + s[i:]
		case 1:
			s = s[:i] + s[i+1:]
		default:
			s = s[:i] + " " + bad + " " + s[i+1+r.IntN(min(5, len(s)-i-1)):]
		}
	}
	return s
}

type bdbReader struct {
	t   *testing.T
	emu *emuclient.Client
}

func (b bdbReader) read(addr uint32, n int) []byte {
	d, err := b.emu.Read(addr, n)
	if err != nil {
		b.t.Fatal(err)
	}
	return d
}

func (b bdbReader) u32(d []byte, off int) uint32 { return binary.LittleEndian.Uint32(d[off:]) }

// node confere a árvore do original com a do Go.
func (b bdbReader) node(where string, addr uint32, g *npc.Node) {
	if (addr == 0) != (g == nil) {
		b.t.Fatalf("%s: nó Go %+v, original %#x", where, g, addr)
	}
	if g == nil {
		return
	}
	d := b.read(addr, 16)
	typ := npc.NodeType(b.u32(d, 0))
	if typ != g.Type {
		b.t.Fatalf("%s: tipo do nó Go %d, original %d", where, g.Type, typ)
	}
	switch typ {
	case npc.NodeParameter, npc.NodeNumber, npc.NodeProperty:
		if n := int32(b.u32(d, 4)); n != g.Number {
			b.t.Fatalf("%s: número do nó Go %d, original %d", where, g.Number, n)
		}
	}
	b.node(where+".L", b.u32(d, 8), g.Left)
	b.node(where+".R", b.u32(d, 12), g.Right)
}

func (b bdbReader) text(handle uint32) string {
	if handle == 0 { // AddDynamicString("") dá 0 (o texto NULL)
		return ""
	}
	o, err := b.emu.CallString("_Z16GetDynamicStringm", handle)
	if err != nil {
		b.t.Fatal(err)
	}
	if o.RetStr == nil {
		return "<NULL>"
	}
	return *o.RetStr
}

// compare confere o banco do original com o do Go.
func (b bdbReader) compare(where string, addr uint32, g *npc.BehaviourDatabase) {
	d := b.read(addr, bdbSize)
	n := int(int32(b.u32(d, bdbCount)))
	if n != len(g.Behaviours) || b.u32(d, 8) != 0 {
		b.t.Fatalf("%s: %d regras Go, original %d (início %d)", where, len(g.Behaviours), n, b.u32(d, 8))
	}
	data := b.u32(d, bdbData)
	for i, gb := range g.Behaviours {
		w := fmt.Sprintf("%s regra %d", where, i)
		e := b.read(data+uint32(i*bhSize), bhSize)
		nc, na := int(int32(b.u32(e, bhCondCount))), int(int32(b.u32(e, bhActionCount)))
		if nc != len(gb.Conditions) || na != len(gb.Actions) {
			b.t.Fatalf("%s: %d condições e %d ações Go, original %d e %d", w, len(gb.Conditions), len(gb.Actions), nc, na)
		}
		if nc > 0 {
			cs := b.read(b.u32(e, bhConds), nc*condSize)
			for j, gc := range gb.Conditions {
				c, wc := cs[j*condSize:], fmt.Sprintf("%s condição %d", w, j)
				typ := npc.ConditionType(b.u32(c, 0))
				if typ != gc.Type {
					b.t.Fatalf("%s: tipo Go %d, original %d", wc, gc.Type, typ)
				}
				switch typ {
				case npc.ConditionText:
					if s := b.text(b.u32(c, 4)); s != gc.Text {
						b.t.Fatalf("%s: texto Go %q, original %q", wc, gc.Text, s)
					}
				case npc.ConditionProperty:
					if p := int32(b.u32(c, 12)); p != gc.Property {
						b.t.Fatalf("%s: propriedade Go %d, original %d", wc, gc.Property, p)
					}
				case npc.ConditionParameter:
					if p := int32(b.u32(c, 16)); p != gc.Number {
						b.t.Fatalf("%s: número Go %d, original %d", wc, gc.Number, p)
					}
				case npc.ConditionExpression:
					b.node(wc, b.u32(c, 8), gc.Expression)
				}
			}
		}
		if na > 0 {
			as := b.read(b.u32(e, bhActions), na*actionSize)
			for j, ga := range gb.Actions {
				a, wa := as[j*actionSize:], fmt.Sprintf("%s ação %d", w, j)
				typ := npc.ActionType(b.u32(a, 0))
				if typ != ga.Type {
					b.t.Fatalf("%s: tipo Go %d, original %d", wa, ga.Type, typ)
				}
				if typ == npc.ActionText {
					if s := b.text(b.u32(a, 4)); s != ga.Text {
						b.t.Fatalf("%s: texto Go %q, original %q", wa, ga.Text, s)
					}
					continue
				}
				if typ == npc.ActionRepeat {
					continue
				}
				if num := int32(b.u32(a, 8)); num != ga.Number {
					b.t.Fatalf("%s: número Go %d, original %d", wa, ga.Number, num)
				}
				exprs := []*npc.Node{ga.Expression, ga.Expression2, ga.Expression3}
				nexpr := map[npc.ActionType]int{npc.ActionSetVariable: 1, npc.ActionSetProperty: 1,
					npc.ActionFunction: 1, npc.ActionSetQuestValue: 2, npc.ActionCondition: 2, npc.ActionTeleport: 3}[typ]
				for k := 0; k < 3; k++ {
					if k < nexpr {
						b.node(fmt.Sprintf("%s expressão %d", wa, k+1), b.u32(a, 12+4*k), exprs[k])
					} else if exprs[k] != nil {
						b.t.Fatalf("%s: expressão %d a mais no Go", wa, k+1)
					}
				}
			}
		}
	}
}

func TestBehaviourDatabaseAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	scripts := 1500
	if testing.Short() {
		scripts = 150
	}
	inShards(t, 2, scripts, 601, 602, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		// o NodeTable (InitNonplayer): um store<TNode,256> com a lista vazia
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
		br := bdbReader{t, emu}
		errs := 0
		for k := lo; k < hi; k++ {
			src := bdbScript(r)
			files := memFiles{"/n/b.npc": src}
			if err := emu.OS(map[string]any{"clear": true, "files": files.hex()}); err != nil {
				t.Fatal(err)
			}
			where := fmt.Sprintf("script %d\n%s\n", k, src)
			var logs []string
			rd := script.NewReader(files.scriptEnv(&logs))
			var g *npc.BehaviourDatabase
			gerr := script.Catch(func() {
				rd.Open("/n/b.npc")
				g = npc.NewBehaviourDatabase(rd)
			})
			rsf, err := emu.Alloc(readScriptSize, nil)
			if err != nil {
				t.Fatal(err)
			}
			db, err := emu.Alloc(bdbSize, nil)
			if err != nil {
				t.Fatal(err)
			}
			call(t, emu, "_ZN15TReadScriptFileC1Ev", rsf)
			call(t, emu, "_ZN15TReadScriptFile4openEPc", rsf, emuclient.Str("/n/b.npc"))
			o := call(t, emu, "_ZN18TBehaviourDatabaseC1ER15TReadScriptFile", db, rsf)
			if e := o.ThrownText(); e != errText(gerr) {
				t.Fatalf("%s: exceção Go %q, original %q", where, errText(gerr), e)
			}
			if len(o.Errors()) != 0 || len(logs) != 0 {
				t.Fatalf("%s: logs Go %q, original %q", where, logs, o.Errors())
			}
			if gerr != nil {
				errs++
				if testing.Verbose() && errs < 12 {
					t.Log(errText(gerr), src)
				}
				continue
			}
			br.compare(where, db, g)
			rd.Destroy()
			call(t, emu, "_ZN15TReadScriptFileD1Ev", rsf)
		}
		t.Logf("%d scripts, %d com erro", hi-lo, errs)
	})
}
