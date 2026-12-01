package differential

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/spell"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// A lista de magias do magic.c (fatia 9): InitCircles (com circles.dat
// sorteado no sistema de arquivos falso: bem formado, com lixo, curto, com
// o cabeçalho fora da faixa, ausente), CreateSpell (sílabas que existem,
// que não existem, demais), InitSpells (sobre uma lista suja) e InitMagic,
// comparando a tabela dos anéis e a lista de magias inteiras.

const (
	lsDataPath       = "dat"
	lsIfstreamVtable = 0x08128988 // a vtable de basic_ifstream (o deslocamento da base virtual)
)

// lsCircles sorteia um circles.dat: anéis pela distância ao centro (no
// máximo 32 por anel), às vezes lixo ou o fim antes da hora.
func lsCircles(r *rand.Rand) string {
	w, h := 1+r.IntN(21), 1+r.IntN(21)
	switch r.IntN(12) {
	case 0:
		w = []int{0, 22, -3}[r.IntN(3)]
	case 1:
		h = []int{0, 22}[r.IntN(2)]
	}
	center := min(w, h) / 2
	var b strings.Builder
	fmt.Fprintf(&b, "%d %d\n%d\n", w, h, center)
	counts := map[int]int{}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			ring := max(abs(x-center), abs(y-center))
			if r.IntN(6) == 0 || ring > 9 {
				ring = 10 + r.IntN(20)
			}
			if ring <= 9 {
				if counts[ring] >= 32 {
					ring = 11
				}
				counts[ring]++
			}
			switch r.IntN(200) * min(x+y, 1) { // lixo e o fim só depois do primeiro anel
			case 0:
				b.WriteString("x ")
			case 1:
				return b.String()
			}
			fmt.Fprintf(&b, "%d ", ring)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// lsCompare confere a tabela dos anéis e a lista de magias.
func (w *mgWorld) lsCompare(where string) {
	t := w.t
	b, err := w.emu.Read(mgCircles, spell.NumCircles*mgCircleSize)
	if err != nil {
		t.Fatal(err)
	}
	u := func(b []byte, off int) int32 { return int32(binary.LittleEndian.Uint32(b[off:])) }
	for ring := 0; ring < spell.NumCircles; ring++ {
		c, base := &w.magic.Circles[ring], ring*mgCircleSize
		g := spell.Circle{Count: u(b, base+256)}
		for i := 0; i < 32; i++ {
			g.X[i], g.Y[i] = u(b, base+4*i), u(b, base+128+4*i)
		}
		if g != *c {
			t.Fatalf("%s: anel %d Go %+v, original %+v", where, ring, *c, g)
		}
	}
	sl, err := w.emu.Read(sbSpellList, 36*(spell.MaxSpell+1))
	if err != nil {
		t.Fatal(err)
	}
	for nr := 0; nr <= spell.MaxSpell; nr++ {
		e := sl[36*nr:]
		g := spell.Spell{RuneGr: e[10], RuneNr: e[11], Level: binary.LittleEndian.Uint16(e[16:]),
			RuneLevel: binary.LittleEndian.Uint16(e[18:]), Flags: binary.LittleEndian.Uint16(e[20:]),
			Mana: u(e, 24), SoulPoints: u(e, 28), Amount: u(e, 32)}
		copy(g.Syllable[:], e[:10])
		if p := binary.LittleEndian.Uint32(e[12:]); p != 0 {
			s, err := w.emu.Read(p, 64)
			if err != nil {
				t.Fatal(err)
			}
			g.Comment = cstr(s)
		}
		if s := w.magic.Spells[nr]; g != s {
			t.Fatalf("%s: magia %d Go %+v, original %+v", where, nr, s, g)
		}
	}
}

// lsThrown separa a exceção de texto e a confere com o erro do Go.
func (w *mgWorld) lsThrown(where string, o *emuclient.Result, err error) {
	g := ""
	if err != nil {
		g = err.Error()
	}
	if e := o.ThrownText(); e != g {
		w.t.Fatalf("%s: exceção Go %q, original %q", where, g, e)
	}
	o.Thrown = nil
}

func TestMagicListAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds := 10
	if testing.Short() {
		worlds = 2
	}
	inShards(t, 2, worlds, 511, 512, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for k := lo; k < hi; k++ {
			w := newMgWorld(t, emu, r)
			// a vtable do ifstream é copiada da libstdc++ na carga (relocação de
			// cópia, em .bss); sem ela, o deslocamento da base virtual (o
			// basic_ios, em +0x90) é 0 e o clear(failbit) cai no lugar errado
			w.write(lsIfstreamVtable, le32(0x90))
			if err := emu.WriteGlobalBytes("DATAPATH", append([]byte(lsDataPath), 0)); err != nil {
				t.Fatal(err)
			}
			files := map[string]string{}
			open := func(path string) ([]byte, error) {
				h, ok := files[path]
				if !ok {
					return nil, errors.New("não existe")
				}
				b, _ := hex.DecodeString(h)
				return b, nil
			}
			for n := 0; n < 40; n++ {
				where := fmt.Sprintf("mundo %d op %d", k, n)
				// a lista suja (as sílabas até 40, a runa, os números)
				for nr := 1; nr <= spell.MaxSpell; nr++ {
					s := &w.magic.Spells[nr]
					*s = spell.Spell{Level: uint16(r.IntN(50)), Mana: r.Int32N(100), RuneGr: byte(r.IntN(3))}
					for i := 0; i < r.IntN(4); i++ {
						s.Syllable[i] = byte(1 + r.IntN(40))
					}
					b := make([]byte, 36)
					copy(b, s.Syllable[:])
					b[10] = s.RuneGr
					binary.LittleEndian.PutUint16(b[16:], s.Level)
					binary.LittleEndian.PutUint32(b[24:], uint32(s.Mana))
					w.write(sbSpellList+uint32(36*nr), b)
				}
				var o emuclient.Result
				var err error
				op := r.IntN(6)
				if op <= 1 || op == 4 {
					files = map[string]string{}
					if r.IntN(10) != 0 {
						files[lsDataPath+"/circles.dat"] = hex.EncodeToString([]byte(lsCircles(r)))
					}
					if err := emu.OS(map[string]any{"clear": true, "files": files}); err != nil {
						t.Fatal(err)
					}
				}
				switch op {
				case 0, 1:
					where += fmt.Sprintf(" InitCircles(%d arquivos)", len(files))
					o = call(t, emu, "_Z11InitCirclesv")
					err = w.magic.InitCircles(lsDataPath, open)
				case 4:
					where += fmt.Sprintf(" InitMagic(%d arquivos)", len(files))
					o = call(t, emu, "_Z9InitMagicv")
					err = w.magic.InitMagic(lsDataPath, open, func(string) {})
				case 5:
					where += " ExitMagic"
					o = call(t, emu, "_Z9ExitMagicv")
					w.magic.ExitMagic()
				case 2:
					nr := 1 + r.Int32N(spell.MaxSpell)
					var words []string
					for i, n := 0, r.IntN(15); i < n; i++ {
						words = append(words, []string{"ex", "ura", "gran", "para", "vita", "xyz", "Ex", "ad", "con"}[r.IntN(9)])
					}
					args := []any{nr}
					for _, s := range words {
						args = append(args, emuclient.Str(s))
					}
					args = append(args, emuclient.Str(""))
					where += fmt.Sprintf(" CreateSpell(%d, %q)", nr, words)
					o = call(t, emu, "_Z11CreateSpelliz", args...)
					_, err = w.magic.CreateSpell(nr, words...)
				default:
					where += " InitSpells"
					o = call(t, emu, "_Z10InitSpellsv")
					err = w.magic.InitSpells()
				}
				w.lsThrown(where, &o, err)
				w.same(where, o)
				w.lsCompare(where)
			}
		}
	})
}
