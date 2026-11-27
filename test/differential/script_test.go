package differential

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// Layout de TReadScriptFile (DWARF): 16.344 bytes.
const (
	rsfSize     = 16344
	rsfToken    = 0
	rsfLine     = 12304
	rsfString   = 12316
	rsfDepth    = 16316
	rsfNumber   = 16324
	rsfCoord    = 16328
	rsfSpecial  = 16340
	rsfTextSize = 4000
)

// memFiles é o mesmo conjunto de arquivos para o FakeOS e para o Go.
type memFiles map[string]string

func (m memFiles) hex() map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = fmt.Sprintf("%x", v)
	}
	return out
}

func (m memFiles) scriptEnv(logs *[]string) script.Env {
	return script.Env{
		Open: func(p string) (io.ReadCloser, error) {
			s, ok := m[p]
			if !ok {
				return nil, errors.New("not found")
			}
			return io.NopCloser(strings.NewReader(s)), nil
		},
		Log:      func(t string) { *logs = append(*logs, t) },
		Describe: func(error) (int, string) { return 2, "No such file or directory" }, // ENOENT, como o FakeOS
	}
}

// Fragmentos válidos: cada estado do autômato até o fim do token.
func validFragment(r *rand.Rand) string {
	switch r.IntN(12) {
	case 0:
		return randFrom(r, alphaMixed, 1) + randFrom(r, alphaMixed+"_0123456789", 28) // até 29 caracteres
	case 1:
		return fmt.Sprint(r.Uint32()) // números com overflow de int32
	case 2:
		return fmt.Sprint(r.IntN(300))
	case 3: // strings com escapes (\" \\ \n), quebras de linha e Latin-1
		return "\"" + randFrom(r, alphaMixed+" \n"+latin1, 15) + strings.Repeat(`\"`, r.IntN(2)) +
			strings.Repeat(`\\`, r.IntN(2)) + strings.Repeat(`\n`, r.IntN(2)) + "\""
	case 4: // sequências de bytes (números > 255 são truncados)
		parts := []string{}
		for k := r.IntN(4) + 2; k > 0; k-- {
			parts = append(parts, fmt.Sprint(r.IntN(400)))
		}
		return strings.Join(parts, "-")
	case 5:
		return fmt.Sprintf("[%d,%d,%d]", r.IntN(70000)-1000, -r.IntN(50), r.IntN(16))
	case 6:
		return []string{"<", "<=", "<>", ">", ">=", "-", "->", "=", ",", "(", ")", "{", "}", ";", "!", "$", "%", "[", "[x"}[r.IntN(19)]
	case 7:
		return "# " + randFrom(r, alphaMixed+" "+latin1, 20) + "\n"
	case 8:
		return []string{"\n", " ", "\t", "\r\n", "\n\n"}[r.IntN(5)]
	case 9: // includes que existem (relativo, em subdiretório, absoluto)
		return []string{`@"inc.dat"`, `@"sub/inc2.dat"`, `@"/s/inc.dat"`}[r.IntN(3)]
	case 10:
		return "\xe4" + randFrom(r, alphaLower, 3) // QUIRK: ä (byte 0xE4) não é letra num script
	default:
		return randFrom(r, alphaLower, 6)
	}
}

// Fragmentos inválidos: cada erro do léxico.
func invalidFragment(r *rand.Rand) string {
	return []string{
		strings.Repeat("a", 30+r.IntN(5)), // identifier too long (QUIRK: 30)
		"1-x", "1-",                       // bytes malformados
		"[1, 2,3]", "[1,2]", "[1,2,3", "[-", "[1,2,x]", // coordenadas malformadas
		"\"sem fim", "\"escape no fim\\", // string aberta
		`@x`, `@"`, `@"nao.dat"`, `@"rec.dat"`, // includes inválidos
		string([]byte{byte(r.UintN(256))}), // qualquer byte, inclusive NUL
	}[r.IntN(15)]
}

func randomScript(r *rand.Rand, n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		if r.IntN(100) < 96 { // 4% inválidos: em média ~2 por script de 60 fragmentos
			b.WriteString(validFragment(r))
		} else {
			b.WriteString(invalidFragment(r))
		}
		if r.IntN(3) != 0 {
			b.WriteByte(" \n"[r.IntN(2)])
		}
	}
	return b.String()
}

// rsfState lê os campos de TReadScriptFile do emulador.
type rsfState struct {
	token, depth, number int32
	line                 int32
	text                 []byte
	coord                [3]int32
	special              byte
}

func readRSF(t *testing.T, emu *emuclient.Client, obj uint32) rsfState {
	t.Helper()
	// Só as duas regiões comparadas: o token (início) e de Line até o fim.
	head, err := emu.Read(obj, 4)
	if err != nil {
		t.Fatal(err)
	}
	tail, err := emu.Read(obj+rsfLine, rsfSize-rsfLine)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, rsfSize)
	copy(b, head)
	copy(b[rsfLine:], tail)
	i32 := func(off int) int32 { return int32(binary.LittleEndian.Uint32(b[off:])) }
	s := rsfState{token: i32(rsfToken), depth: i32(rsfDepth), number: i32(rsfNumber), special: b[rsfSpecial],
		text: b[rsfString : rsfString+rsfTextSize]}
	if s.depth >= 0 && s.depth < 3 {
		s.line = i32(rsfLine + 4*int(s.depth))
	}
	for k := range s.coord {
		s.coord[k] = i32(rsfCoord + 4*k)
	}
	return s
}

func TestScriptReaderAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	r := rand.New(rand.NewPCG(27, 28))
	scripts, opsPerScript := 900, 80
	if testing.Short() {
		scripts = 60
	}
	ops := 0
	for sc := 0; sc < scripts; sc++ {
		files := memFiles{
			"/s/m.dat":        randomScript(r, 60),
			"/s/inc.dat":      randomScript(r, 8),
			"/s/sub/inc2.dat": randomScript(r, 5) + ` @"inc3.dat" ` + randomScript(r, 3), // relativo a /s/sub/
			"/s/sub/inc3.dat": randomScript(r, 4),
			"/s/rec.dat":      `@"rec.dat"`, // recursão até estourar
		}
		if err := emu.OS(map[string]any{"clear": true, "files": files.hex()}); err != nil {
			t.Fatal(err)
		}
		obj, err := emu.Alloc(rsfSize, nil)
		if err != nil {
			t.Fatal(err)
		}
		call(t, emu, "_ZN15TReadScriptFileC1Ev", obj)
		var logs []string
		g := script.NewReader(files.scriptEnv(&logs))

		step := func(desc string, emFn string, emArgs []any, goFn func()) (stop bool) {
			ops++
			logs = logs[:0]
			o := call(t, emu, emFn, append([]any{obj}, emArgs...)...)
			gerr := script.Catch(goFn)
			if errText(gerr) != o.ThrownText() {
				t.Fatalf("script %d %s: erro Go %q, original %q\n--- m.dat ---\n%q", sc, desc, errText(gerr), o.ThrownText(), files["/s/m.dat"])
			}
			if strings.Join(logs, "") != strings.Join(o.Errors(), "") {
				t.Fatalf("script %d %s: logs Go %q, original %q", sc, desc, logs, o.Errors())
			}
			if gerr != nil {
				return true
			}
			st := readRSF(t, emu, obj)
			if st.depth != g.Depth() || st.line != g.Line() {
				t.Fatalf("script %d %s: depth/linha Go %d/%d, original %d/%d", sc, desc, g.Depth(), g.Line(), st.depth, st.line)
			}
			if script.Token(st.token) != g.Token() {
				t.Fatalf("script %d %s: token Go %d, original %d\n%q", sc, desc, g.Token(), st.token, files["/s/m.dat"])
			}
			switch g.Token() {
			case script.Identifier, script.String:
				if cstr(st.text) != g.RawText() {
					t.Fatalf("script %d %s: texto Go %q, original %q", sc, desc, g.RawText(), cstr(st.text))
				}
			case script.Number:
				if st.number != g.RawNumber() {
					t.Fatalf("script %d %s: número Go %d, original %d", sc, desc, g.RawNumber(), st.number)
				}
			case script.Bytes:
				want := g.GetBytesequence()
				if !bytes.Equal(st.text[:len(want)], want) {
					t.Fatalf("script %d %s: bytes Go %v, original %v", sc, desc, want, st.text[:len(want)])
				}
			case script.Coordinate:
				if x, y, z := g.RawCoordinate(); st.coord != [3]int32{x, y, z} {
					t.Fatalf("script %d %s: coord Go %d,%d,%d, original %v", sc, desc, x, y, z, st.coord)
				}
			case script.Special:
				if st.special != g.RawSpecial() {
					t.Fatalf("script %d %s: especial Go %q, original %q", sc, desc, g.RawSpecial(), st.special)
				}
			case script.EndOfFile:
				return desc != "open" // logo depois do open o token ainda é o inicial
			}
			return false
		}

		if step("open", "_ZN15TReadScriptFile4openEPc", []any{emuclient.Str("/s/m.dat")}, func() { g.Open("/s/m.dat") }) {
			continue
		}
		i32 := emuclient.Out("i32")
		for k := 0; k < opsPerScript; k++ {
			var stop bool
			// Leituras tipadas quase sempre encontram o tipo errado e encerram
			// o script com exceção (cada uma corta a leitura, em média, em 1/p
			// operações); ficam em 3% para o léxico percorrer o arquivo.
			op := r.IntN(233)
			if op >= 7 {
				op = 7
			}
			switch op {
			case 0:
				stop = step("readIdentifier", "_ZN15TReadScriptFile14readIdentifierEv", nil, func() { g.ReadIdentifier() })
			case 1:
				stop = step("readNumber", "_ZN15TReadScriptFile10readNumberEv", nil, func() { g.ReadNumber() })
			case 2:
				stop = step("readString", "_ZN15TReadScriptFile10readStringEv", nil, func() { g.ReadString() })
			case 3:
				c := "=,(){}-<"[r.IntN(8)]
				stop = step(fmt.Sprintf("readSymbol(%q)", c), "_ZN15TReadScriptFile10readSymbolEc", []any{int(c)}, func() { g.ReadSymbol(c) })
			case 4:
				stop = step("readCoordinate", "_ZN15TReadScriptFile14readCoordinateERiS0_S0_", []any{i32, i32, i32}, func() { g.ReadCoordinate() })
			case 5:
				stop = step("readBytesequence", "_ZN15TReadScriptFile16readBytesequenceEv", nil, func() { g.ReadBytesequence() })
			case 6:
				stop = step("readSpecial", "_ZN15TReadScriptFile11readSpecialEv", nil, func() { g.ReadSpecial() })
			default:
				stop = step("nextToken", "_ZN15TReadScriptFile9nextTokenEv", nil, func() { g.NextToken() })
			}
			if stop {
				break
			}
		}
		// Destrutor: o Go registra o mesmo aviso se ainda houver arquivo aberto.
		// Depois do erro de recursão o original lê fora do vetor (indefinido): fica de fora.
		if g.Depth() < 3 {
			logs = logs[:0]
			o := call(t, emu, "_ZN15TReadScriptFileD1Ev", obj)
			g.Destroy()
			if strings.Join(logs, "") != strings.Join(o.Errors(), "") {
				t.Fatalf("script %d destrutor: logs Go %q, original %q", sc, logs, o.Errors())
			}
		}
	}
	t.Logf("%d operações comparadas em %d scripts", ops, scripts)
	if !testing.Short() && ops < 10000 {
		t.Fatalf("só %d operações: o gerador não está percorrendo os scripts", ops)
	}
}
