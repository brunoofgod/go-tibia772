package differential

import (
	"bytes"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/stringtable"
	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Alfabetos dos geradores: o bastante para exercitar espaços, curingas,
// escapes e o Latin-1 alemão (com e sem sinal), sem o byte NUL.
const (
	alphaLower = "abcdefghijklmnopqrstuvwxyz"
	alphaMixed = alphaLower + "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	spaces     = " \t\n\r\v\f"
	punct      = "'\"#\\!?*.,$-_%"
	latin1     = "\xe4\xf6\xfc\xc4\xd6\xdc\xdf\xd7\xf7\xff\xa0\xe0\xc0\xde\xfe"
	anyChars   = alphaMixed + "0123456789" + spaces + punct + latin1
)

func randFrom(r *rand.Rand, alphabet string, maxLen int) string {
	n := r.IntN(maxLen + 1)
	b := make([]byte, n)
	for i := range b {
		b[i] = alphabet[r.IntN(len(alphabet))]
	}
	return string(b)
}

// cstr lê um buffer devolvido pelo emulador até o terminador.
func cstr(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		return string(b[:i])
	}
	return string(b)
}

func sameErrors(t *testing.T, what string, original []string, goErrs ...error) {
	t.Helper()
	var got []string
	for _, e := range goErrs {
		if e != nil {
			got = append(got, e.Error())
		}
	}
	if strings.Join(got, "|") != strings.Join(original, "|") {
		t.Fatalf("%s: erros Go %q, original %q", what, got, original)
	}
}

func TestCharsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	r := rand.New(rand.NewPCG(5, 6))
	values := make([]int32, 0, 3000)
	for c := int32(-300); c <= 300; c++ { // todos os chars, com e sem sinal
		values = append(values, c)
	}
	for i := 0; i < 2000; i++ { // e o byte-baixo de ints quaisquer
		values = append(values, int32(r.Uint32()))
	}
	for _, f := range []struct {
		fn   string
		isFn func(int32) bool
		toFn func(int32) int32
	}{
		{"_Z7isSpacei", text.IsSpace, nil},
		{"_Z7isAlphai", text.IsAlpha, nil},
		{"_Z10isEngAlphai", text.IsEngAlpha, nil},
		{"_Z7isDigiti", text.IsDigit, nil},
		{"_Z7toLoweri", nil, text.ToLower},
		{"_Z7toUpperi", nil, text.ToUpper},
	} {
		t.Run(f.fn, func(t *testing.T) {
			for _, c := range values {
				o := call(t, emu, f.fn, c)
				if f.isFn != nil {
					if got := f.isFn(c); got != (o.EAX&0xFF != 0) {
						t.Fatalf("%s(%d): Go %v, original %d", f.fn, c, got, o.EAX&0xFF)
					}
				} else if got := f.toFn(c); got != o.EAXI32 {
					t.Fatalf("%s(%d): Go %d, original %d", f.fn, c, got, o.EAXI32)
				}
			}
		})
	}
}

// Substantivos que cobrem as exceções e cada regra de Plural.
var nouns = []string{
	"knife", "throwing knife", "orc spearman", "deer", "dead deer", "sheep",
	"black sheep", "fish", "box", "bus", "torch", "bench", "monarch", "dish",
	"key", "fly", "toy", "boy", "spy", "wolf", "elf", "roof", "leaf", "potato",
	"x", "s", "sword", "SWORD", "Hy", "LF", "\xe4h", "", "o",
}

func randomObjectName(r *rand.Rand) string {
	prefix := []string{"a ", "an ", "some ", "", "A ", "a", "an", "a  "}[r.IntN(8)]
	noun := nouns[r.IntN(len(nouns))]
	if r.IntN(3) == 0 {
		noun = randFrom(r, alphaMixed+latin1+" ", 20)
	}
	if r.IntN(4) == 0 {
		noun += " of " + randFrom(r, alphaLower+" ", 15)
	}
	s := prefix + noun
	if r.IntN(10) == 0 { // nomes longos: o QUIRK do memmove de tamanho fixo
		s = prefix + randFrom(r, alphaLower, 10) + strings.Repeat("y", 40+r.IntN(12))
	}
	if len(s) > 60 { // acima disso o original estoura buffers (comportamento indefinido)
		s = s[:60]
	}
	return s
}

func randomCount(r *rand.Rand) int32 {
	switch r.IntN(8) {
	case 0:
		return 1
	case 1:
		return 0
	case 2:
		return -1 - r.Int32N(1000)
	case 3:
		return 2147483647
	case 4:
		return r.Int32N(1 << 30)
	default:
		return 2 + r.Int32N(200)
	}
}

func TestStringsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	n := cases(t)
	r := rand.New(rand.NewPCG(7, 8))

	t.Run("IsCountable", func(t *testing.T) {
		for i := 0; i < n; i++ {
			name := randomObjectName(r)
			o := call(t, emu, "_Z11IsCountablePKc", emuclient.Str(name))
			if got := text.IsCountable(name); got != (o.EAX&0xFF != 0) {
				t.Fatalf("IsCountable(%q): Go %v, original %d", name, got, o.EAX&0xFF)
			}
		}
	})

	t.Run("Plural", func(t *testing.T) {
		for i := 0; i < n; i++ {
			name, count := randomObjectName(r), randomCount(r)
			o, err := emu.CallString("_Z6PluralPKci", emuclient.Str(name), count)
			if err != nil {
				t.Fatal(err)
			}
			if got := text.Plural(name, count); got != *o.RetStr {
				t.Fatalf("Plural(%q, %d): Go %q, original %q", name, count, got, *o.RetStr)
			}
		}
	})

	t.Run("SearchForWord", func(t *testing.T) {
		for i := 0; i < n; i++ {
			txt := randFrom(r, "abcAB1 \t"+"\xe4\xc4!$", 30)
			var pattern string
			switch r.IntN(4) {
			case 0: // pedaço do próprio texto, a partir de um ponto qualquer
				if len(txt) > 0 {
					s := r.IntN(len(txt))
					pattern = txt[s : s+r.IntN(len(txt)-s+1)]
				}
			case 1:
				pattern = ""
			default:
				pattern = randFrom(r, "abcAB1\xe4\xc4", 3)
			}
			if r.IntN(3) == 0 {
				pattern += "$"
			}
			o := call(t, emu, "_Z13SearchForWordPcS_", emuclient.Str(pattern), emuclient.Str(txt))
			want := -1
			if o.EAX != 0 {
				want = int(o.EAX - o.Args[1])
			}
			got, gerr := text.SearchForWord(pattern, txt)
			if got != want {
				t.Fatalf("SearchForWord(%q, %q): Go %d, original %d", pattern, txt, got, want)
			}
			sameErrors(t, "SearchForWord", o.Errors(), gerr)
		}
	})

	t.Run("SearchForNumber", func(t *testing.T) {
		for i := 0; i < n; i++ {
			txt := randFrom(r, "12a x\t", 30)
			num := r.Int32N(6) - 1
			o := call(t, emu, "_Z15SearchForNumberiPc", num, emuclient.Str(txt))
			want := -1
			if o.EAX != 0 {
				want = int(o.EAX - o.Args[1])
			}
			got, gerr := text.SearchForNumber(num, txt)
			if got != want {
				t.Fatalf("SearchForNumber(%d, %q): Go %d, original %d", num, txt, got, want)
			}
			sameErrors(t, "SearchForNumber", o.Errors(), gerr)
		}
	})

	t.Run("MatchString", func(t *testing.T) {
		for i := 0; i < n; i++ {
			s := randFrom(r, "abAB\xe4\xc4", 10)
			var pattern string
			if r.IntN(2) == 0 && len(s) > 0 { // derivado de s: muitos casos positivos
				b := []byte(s)
				for k := range b {
					if r.IntN(4) == 0 {
						b[k] = "?*"[r.IntN(2)]
					}
				}
				pattern = string(b)
			} else {
				pattern = randFrom(r, "ab*?A\xe4", 8)
			}
			o := call(t, emu, "_Z11MatchStringPcS_", emuclient.Str(pattern), emuclient.Str(s))
			if got := text.MatchString(pattern, s); got != (o.EAX&0xFF != 0) {
				t.Fatalf("MatchString(%q, %q): Go %v, original %d", pattern, s, got, o.EAX&0xFF)
			}
		}
	})

	t.Run("AddSlashes", func(t *testing.T) {
		for i := 0; i < n; i++ {
			s := randFrom(r, anyChars, 30)
			o := call(t, emu, "_Z10AddSlashesPcPKc", emuclient.Buf(2*len(s)+1), emuclient.Str(s))
			if got, want := text.AddSlashes(s), cstr(o.OutBytes(0)); got != want {
				t.Fatalf("AddSlashes(%q): Go %q, original %q", s, got, want)
			}
		}
	})

	t.Run("Trim(char*)", func(t *testing.T) {
		for i := 0; i < n; i++ {
			s := randFrom(r, spaces, 3) + randFrom(r, anyChars, 20) + randFrom(r, spaces, 3)
			o := call(t, emu, "_Z4TrimPc", emuclient.Bytes([]byte(s+"\x00")))
			if got, want := text.Trim(s), cstr(o.OutBytes(0)); got != want {
				t.Fatalf("Trim(%q): Go %q, original %q", s, got, want)
			}
		}
	})

	t.Run("Trim(char*,char*)", func(t *testing.T) {
		for i := 0; i < n; i++ {
			s := randFrom(r, spaces, 3) + randFrom(r, anyChars, 20) + randFrom(r, spaces, 3)
			o := call(t, emu, "_Z4TrimPcS_", emuclient.Buf(len(s)+1), emuclient.Str(s))
			if got, want := text.Trim(s), cstr(o.OutBytes(0)); got != want {
				t.Fatalf("Trim(%q): Go %q, original %q", s, got, want)
			}
		}
	})

	t.Run("ChangeWildcards", func(t *testing.T) {
		for i := 0; i < n; i++ {
			s := randFrom(r, anyChars, 30)
			o := call(t, emu, "_Z15ChangeWildcardsPc", emuclient.Bytes([]byte(s+"\x00")))
			if got, want := text.ChangeWildcards(s), cstr(o.OutBytes(0)); got != want {
				t.Fatalf("ChangeWildcards(%q): Go %q, original %q", s, got, want)
			}
		}
	})

	t.Run("Capitals", func(t *testing.T) {
		for i := 0; i < n; i++ {
			s := randFrom(r, anyChars, 30)
			o := call(t, emu, "_Z8CapitalsPc", emuclient.Bytes([]byte(s+"\x00")))
			if got, want := text.Capitals(s), cstr(o.OutBytes(0)); got != want {
				t.Fatalf("Capitals(%q): Go %q, original %q", s, got, want)
			}
			if o.EAX != o.Args[0] {
				t.Fatal("Capitals deveria devolver o próprio buffer")
			}
		}
	})
}

func TestDynamicStringsAgainstOriginal(t *testing.T) {
	t.Parallel()                     // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t) // processo novo: tabela original vazia
	n := cases(t)
	r := rand.New(rand.NewPCG(9, 10))
	var table stringtable.Dynamic
	var live []uint32

	randomNumber := func() uint32 {
		switch {
		case len(live) > 0 && r.IntN(10) < 8:
			return live[r.IntN(len(live))]
		case r.IntN(3) == 0:
			return 0
		default:
			return r.Uint32N(5000)
		}
	}

	for i := 0; i < n; i++ {
		switch op := r.IntN(20); {
		case op < 9: // Add
			var s string
			switch r.IntN(20) {
			case 0:
				s = ""
			case 1:
				s = randFrom(r, alphaMixed+latin1, 9000)
			case 2:
				s = strings.Repeat("z", []int{32767, 32768, 40000, 32766}[r.IntN(4)])
			default:
				s = randFrom(r, alphaMixed+latin1+punct+" ", 60)
			}
			o := call(t, emu, "_Z16AddDynamicStringPc", emuclient.Str(s))
			got, gerr := table.Add(s)
			if got != o.EAX {
				t.Fatalf("op %d Add(len %d): Go %d, original %d", i, len(s), got, o.EAX)
			}
			sameErrors(t, "Add", o.Errors(), gerr)
			if got != 0 {
				live = append(live, got)
			}
		case op < 14: // Get
			num := randomNumber()
			o, err := emu.CallString("_Z16GetDynamicStringm", num)
			if err != nil {
				t.Fatal(err)
			}
			got, gerr := table.Get(num)
			if o.RetStr == nil {
				if gerr == nil && num != 0 {
					t.Fatalf("op %d Get(%d): Go %q, original NULL", i, num, got)
				}
			} else if got != *o.RetStr || gerr != nil {
				t.Fatalf("op %d Get(%d): Go %q (%v), original %q", i, num, got, gerr, *o.RetStr)
			}
			sameErrors(t, "Get", o.Errors(), gerr)
		case op < 19: // Delete
			num := randomNumber()
			o := call(t, emu, "_Z19DeleteDynamicStringm", num)
			gerr := table.Delete(num)
			sameErrors(t, "Delete", o.Errors(), gerr)
			if gerr == nil {
				for k, v := range live {
					if v == num {
						live = append(live[:k], live[k+1:]...)
						break
					}
				}
			}
		default: // Cleanup
			o := call(t, emu, "_Z21CleanupDynamicStringsv")
			sameErrors(t, "Cleanup", o.Errors(), table.Cleanup()...)
		}
	}
	// Ao final, todo texto vivo tem que ser igual nos dois.
	for _, num := range live {
		o, err := emu.CallString("_Z16GetDynamicStringm", num)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := table.Get(num)
		if o.RetStr == nil || got != *o.RetStr {
			t.Fatalf("texto final %d difere", num)
		}
	}
}

func TestMudincStringsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	n := cases(t)
	r := rand.New(rand.NewPCG(25, 26))

	for _, f := range []struct {
		fn   string
		goFn func(string) string
	}{
		{"_Z8strLowerPc", text.LowerString},
		{"_Z8strUpperPc", text.UpperString},
	} {
		t.Run(f.fn, func(t *testing.T) {
			for i := 0; i < n; i++ {
				s := randFrom(r, anyChars, 30)
				o := call(t, emu, f.fn, emuclient.Bytes([]byte(s+"\x00")))
				if got, want := f.goFn(s), cstr(o.OutBytes(0)); got != want {
					t.Fatalf("%s(%q): Go %q, original %q", f.fn, s, got, want)
				}
				if o.EAX != o.Args[0] {
					t.Fatal("deveria devolver o próprio buffer")
				}
			}
		})
	}

	t.Run("stricmp", func(t *testing.T) {
		for i := 0; i < n; i++ {
			a := randFrom(r, "abAB\xe4\xc4\xdf", 6)
			b := a
			switch r.IntN(3) {
			case 0: // variação de caixa do mesmo texto
				b = text.UpperString(a)
			case 1:
				b = randFrom(r, "abAB\xe4\xc4\xdf", 6)
			default: // prefixo ou extensão
				b = a + randFrom(r, "a\xe4", 2)
			}
			limit := int32(r.IntN(9)) - 1 // -1 = sem limite
			o := call(t, emu, "_Z7stricmpPcS_i", emuclient.Str(a), emuclient.Str(b), limit)
			if got := text.CompareFold(a, b, limit); got != o.EAXI32 {
				t.Fatalf("stricmp(%q, %q, %d): Go %d, original %d", a, b, limit, got, o.EAXI32)
			}
		}
	})

	t.Run("findFirst/findLast", func(t *testing.T) {
		for i := 0; i < n; i++ {
			s := randFrom(r, "ab/.\xe4", 15)
			c := "ab/.\xe4x"[r.IntN(6)]
			idx := func(o emuclient.Result) int {
				if o.EAX == 0 {
					return -1
				}
				return int(o.EAX - o.Args[0])
			}
			o := call(t, emu, "_Z9findFirstPcc", emuclient.Str(s), int(c))
			if got := text.IndexOf(s, c); got != idx(o) {
				t.Fatalf("findFirst(%q, %q): Go %d, original %d", s, c, got, idx(o))
			}
			o = call(t, emu, "_Z8findLastPcc", emuclient.Str(s), int(c)) // c == 0 é indefinido: fora do teste
			if got := text.LastIndexOf(s, c); got != idx(o) {
				t.Fatalf("findLast(%q, %q): Go %d, original %d", s, c, got, idx(o))
			}
		}
		o := call(t, emu, "_Z9findFirstPcc", emuclient.Str("abc"), 0) // terminador
		if int(o.EAX-o.Args[0]) != text.IndexOf("abc", 0) {
			t.Fatal("findFirst com c == 0")
		}
	})
}
