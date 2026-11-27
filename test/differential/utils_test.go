package differential

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"strings"
	"syscall"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/kernel"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
	"github.com/brunoofgod/go-tibia772/internal/platform/fsutil"
	"github.com/brunoofgod/go-tibia772/internal/platform/glibcrand"
	"github.com/brunoofgod/go-tibia772/internal/platform/logging"
	"github.com/brunoofgod/go-tibia772/internal/platform/mail"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// errText converte um erro Go no texto da exceção equivalente do original.
func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestCoordinatesAndValAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	n := cases(t)
	r := rand.New(rand.NewPCG(11, 12))
	coord := func() int32 {
		switch r.IntN(3) {
		case 0:
			return 0x6000 + r.Int32N(0x4000) // dentro do mapa
		case 1:
			return r.Int32N(0x4000) - 0x2000 // faixa relativa
		default:
			return int32(r.Uint32()) // qualquer coisa: overflow
		}
	}
	t.Run("Pack", func(t *testing.T) {
		for i := 0; i < n; i++ {
			x, y, z := coord(), coord(), r.Int32N(40)-20
			if o := call(t, emu, "_Z22PackAbsoluteCoordinateiii", x, y, z); o.EAX != kernel.PackAbsoluteCoordinate(x, y, z) {
				t.Fatalf("Absolute(%d,%d,%d): Go %#x, original %#x", x, y, z, kernel.PackAbsoluteCoordinate(x, y, z), o.EAX)
			}
			if o := call(t, emu, "_Z22PackRelativeCoordinateiii", x, y, z); o.EAX != kernel.PackRelativeCoordinate(x, y, z) {
				t.Fatalf("Relative(%d,%d,%d): Go %#x, original %#x", x, y, z, kernel.PackRelativeCoordinate(x, y, z), o.EAX)
			}
		}
	})
	t.Run("Unpack", func(t *testing.T) {
		i32 := emuclient.Out("i32")
		for i := 0; i < n; i++ {
			p := r.Uint32()
			o := call(t, emu, "_Z24UnpackAbsoluteCoordinatemRiS_S_", p, i32, i32, i32)
			if x, y, z := kernel.UnpackAbsoluteCoordinate(p); int64(x) != o.OutInt(0) || int64(y) != o.OutInt(1) || int64(z) != o.OutInt(2) {
				t.Fatalf("UnpackAbsolute(%#x): Go %d,%d,%d", p, x, y, z)
			}
			o = call(t, emu, "_Z24UnpackRelativeCoordinatemRiS_S_", p, i32, i32, i32)
			if x, y, z := kernel.UnpackRelativeCoordinate(p); int64(x) != o.OutInt(0) || int64(y) != o.OutInt(1) || int64(z) != o.OutInt(2) {
				t.Fatalf("UnpackRelative(%#x): Go %d,%d,%d", p, x, y, z)
			}
		}
	})
	t.Run("val", func(t *testing.T) {
		for c := 0; c < 256; c++ {
			if o := call(t, emu, "_Z3valc", c); o.EAXI32 != text.HexValue(byte(c)) {
				t.Fatalf("val(%#x): Go %d, original %d", c, text.HexValue(byte(c)), o.EAXI32)
			}
		}
	})
}

func TestRandomAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	n := cases(t)
	r := rand.New(rand.NewPCG(13, 14))
	for _, seed := range []uint32{1, 0, 42, 0xFFFFFFFF, r.Uint32()} {
		if err := emu.Seed(seed); err != nil {
			t.Fatal(err)
		}
		src := glibcrand.New(seed)
		for i := 0; i < n/5; i++ {
			min := r.Int32N(200) - 100
			max := min + r.Int32N(300) - 50 // ~1/6 dos casos com faixa vazia
			if i%50 == 0 {
				min, max = -2147483648, 2147483647 // span estoura para 0
			}
			o := call(t, emu, "_Z6randomii", min, max)
			if got := kernel.RandomBetween(src, min, max); got != o.EAXI32 {
				t.Fatalf("seed %d #%d random(%d,%d): Go %d, original %d", seed, i, min, max, got, o.EAXI32)
			}
		}
	}
}

// emuObject é um objeto C++ de 16 bytes {vtable, Data, Size, Position} no emulador.
type emuObject struct {
	emu  *emuclient.Client
	addr uint32
}

func (o emuObject) fields(t *testing.T) (data uint32, size, pos int32) {
	t.Helper()
	b, err := o.emu.Read(o.addr, 16)
	if err != nil {
		t.Fatal(err)
	}
	return binary.LittleEndian.Uint32(b[4:]), int32(binary.LittleEndian.Uint32(b[8:])), int32(binary.LittleEndian.Uint32(b[12:]))
}

func newEmuObject(t *testing.T, emu *emuclient.Client, ctor string, args ...any) emuObject {
	t.Helper()
	addr, err := emu.Alloc(16, nil)
	if err != nil {
		t.Fatal(err)
	}
	call(t, emu, ctor, append([]any{addr}, args...)...)
	return emuObject{emu, addr}
}

func randomBytes(r *rand.Rand, n int) []byte {
	b := make([]byte, n)
	for i := range b {
		switch r.IntN(4) {
		case 0:
			b[i] = 0
		case 1:
			b[i] = 0xFF
		default:
			b[i] = byte(r.UintN(256))
		}
	}
	return b
}

func TestReadBufferAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	n := cases(t)
	r := rand.New(rand.NewPCG(15, 16))
	for done := 0; done < n; {
		size := r.IntN(40)
		if r.IntN(2) == 0 { // buffers minúsculos: as bordas (1 byte sobrando etc.) aparecem muito mais
			size = r.IntN(8)
		}
		data := randomBytes(r, size)
		if r.IntN(4) == 0 && len(data) >= 2 { // força cabeçalhos de string plausíveis
			binary.LittleEndian.PutUint16(data, uint16(r.IntN(len(data))))
		}
		dataAddr, err := emu.Alloc(len(data)+1, data)
		if err != nil {
			t.Fatal(err)
		}
		obj := newEmuObject(t, emu, "_ZN11TReadBufferC1EPhi", dataAddr, len(data))
		g := stream.NewReadBuffer(bytes.Clone(data))
		for k := r.IntN(15) + 1; k > 0; k-- {
			done++
			var desc, goVal, emVal string
			var goErr error
			var o emuclient.Result
			switch op := r.IntN(11); op {
			case 0:
				v, err := g.ReadByte()
				o, goVal, goErr, desc = call(t, emu, "_ZN11TReadBuffer8readByteEv", obj.addr), fmt.Sprint(v), err, "readByte"
				emVal = fmt.Sprint(o.EAX & 0xFF)
			case 1:
				v, err := g.ReadWord()
				o, goVal, goErr, desc = call(t, emu, "_ZN11TReadBuffer8readWordEv", obj.addr), fmt.Sprint(v), err, "readWord"
				emVal = fmt.Sprint(o.EAX & 0xFFFF)
			case 2:
				v, err := g.ReadQuad()
				o, goVal, goErr, desc = call(t, emu, "_ZN11TReadBuffer8readQuadEv", obj.addr), fmt.Sprint(v), err, "readQuad"
				emVal = fmt.Sprint(o.EAX)
			case 3:
				m := r.IntN(10)
				buf := make([]byte, m)
				goErr = g.ReadBytes(buf)
				o, desc = call(t, emu, "_ZN11TReadBuffer9readBytesEPhi", obj.addr, emuclient.Buf(m+1), m), fmt.Sprintf("readBytes(%d)", m)
				if goErr == nil {
					goVal, emVal = fmt.Sprintf("%x", buf), fmt.Sprintf("%x", o.OutBytes(0)[:m])
				}
			case 4:
				o, desc = call(t, emu, "_ZN11TReadBuffer3eofEv", obj.addr), "eof"
				goVal, emVal = fmt.Sprint(g.EOF()), fmt.Sprint(o.EAX&0xFF != 0)
			case 5:
				m := int32(r.IntN(12)) - g.Position() // nunca antes do início
				if r.IntN(2) == 0 {
					m = int32(r.IntN(8))
				}
				goErr = g.Skip(m)
				o, desc = call(t, emu, "_ZN11TReadBuffer4skipEi", obj.addr, m), fmt.Sprintf("skip(%d)", m)
			case 6:
				v, err := stream.ReadFlag(g)
				o, goVal, goErr, desc = call(t, emu, "_ZN11TReadStream8readFlagEv", obj.addr), fmt.Sprint(v), err, "readFlag"
				emVal = fmt.Sprint(o.EAX&0xFF != 0)
			case 7:
				// readString: pula os casos indefinidos (tamanho uint32 >= 2^31)
				p := int(g.Position())
				if p+6 <= len(data) && binary.LittleEndian.Uint16(data[p:]) == 0xFFFF && binary.LittleEndian.Uint32(data[p+2:]) >= 1<<31 {
					continue
				}
				max := int32(r.IntN(20)) + 1
				if r.IntN(3) == 0 {
					max = -1
				}
				v, err := stream.ReadString(g, max)
				bufSize := 64
				if max > 0 {
					bufSize = int(max)
				}
				o, goVal, goErr, desc = call(t, emu, "_ZN11TReadStream10readStringEPci", obj.addr, emuclient.Buf(bufSize), max), v, err, fmt.Sprintf("readString(%d)", max)
				if goErr == nil {
					emVal = cstr(o.OutBytes(0))
				} else {
					goVal = ""
				}
			case 8: // implementações-base (byte a byte) sobre o mesmo buffer
				v, err := stream.BaseReadWord(g)
				o, goVal, goErr, desc = call(t, emu, "_ZN11TReadStream8readWordEv", obj.addr), fmt.Sprint(v), err, "base readWord"
				emVal = fmt.Sprint(o.EAX & 0xFFFF)
			case 9:
				v, err := stream.BaseReadQuad(g)
				o, goVal, goErr, desc = call(t, emu, "_ZN11TReadStream8readQuadEv", obj.addr), fmt.Sprint(v), err, "base readQuad"
				emVal = fmt.Sprint(o.EAX)
			default:
				m := r.IntN(8)
				buf := make([]byte, m)
				goErr = stream.BaseReadBytes(g, buf)
				o, desc = call(t, emu, "_ZN11TReadStream9readBytesEPhi", obj.addr, emuclient.Buf(m+1), m), fmt.Sprintf("base readBytes(%d)", m)
				if goErr == nil {
					goVal, emVal = fmt.Sprintf("%x", buf), fmt.Sprintf("%x", o.OutBytes(0)[:m])
				}
			}
			if errText(goErr) != o.ThrownText() {
				t.Fatalf("data %x %s: erro Go %q, exceção original %q", data, desc, errText(goErr), o.ThrownText())
			}
			if goErr == nil && goVal != emVal {
				t.Fatalf("data %x %s: Go %s, original %s", data, desc, goVal, emVal)
			}
			if _, _, pos := obj.fields(t); pos != g.Position() {
				t.Fatalf("data %x %s: posição Go %d, original %d", data, desc, g.Position(), pos)
			}
		}
	}
}

// writeOp aplica uma operação de escrita aleatória nos dois lados.
func writeOp(t *testing.T, r *rand.Rand, emu *emuclient.Client, obj emuObject, prefix string, g stream.Writer, base bool) (string, error, emuclient.Result) {
	switch op := r.IntN(9); {
	case op == 0:
		v := byte(r.UintN(256))
		return fmt.Sprintf("writeByte(%d)", v), g.WriteByte(v), call(t, emu, prefix+"9writeByteEh", obj.addr, int(v))
	case op == 1 && !base:
		v := uint16(r.UintN(1 << 16))
		return fmt.Sprintf("writeWord(%d)", v), g.WriteWord(v), call(t, emu, prefix+"9writeWordEt", obj.addr, int(v))
	case op == 2 && !base:
		v := r.Uint32()
		return fmt.Sprintf("writeQuad(%d)", v), g.WriteQuad(v), call(t, emu, prefix+"9writeQuadEm", obj.addr, v)
	case op == 3 && !base:
		b := randomBytes(r, r.IntN(9))
		return fmt.Sprintf("writeBytes(%x)", b), g.WriteBytes(b), call(t, emu, prefix+"10writeBytesEPhi", obj.addr, emuclient.Bytes(b), len(b))
	case op == 4:
		v := r.IntN(2) == 0
		return fmt.Sprintf("writeFlag(%v)", v), stream.WriteFlag(g, v), call(t, emu, "_ZN12TWriteStream9writeFlagEb", obj.addr, map[bool]int{true: 1, false: 0}[v])
	case op == 5:
		s := randFrom(r, alphaMixed+latin1, 10)
		switch r.IntN(8) {
		case 0:
			s = strings.Repeat("L", []int{65534, 65535, 70000}[r.IntN(3)]) // marcador 0xFFFF
		case 1:
			s += "\x00depois" // NUL corta a string C
		}
		return fmt.Sprintf("writeString(len %d)", len(s)), stream.WriteString(g, s), call(t, emu, "_ZN12TWriteStream11writeStringEPc", obj.addr, emuclient.Str(s))
	case op == 6: // implementações-base, byte a byte (falham no meio)
		v := uint16(r.UintN(1 << 16))
		bw := g.(stream.ByteWriter)
		return fmt.Sprintf("base writeWord(%d)", v), stream.BaseWriteWord(bw, v), call(t, emu, "_ZN12TWriteStream9writeWordEt", obj.addr, int(v))
	case op == 7:
		v := r.Uint32()
		bw := g.(stream.ByteWriter)
		return fmt.Sprintf("base writeQuad(%d)", v), stream.BaseWriteQuad(bw, v), call(t, emu, "_ZN12TWriteStream9writeQuadEm", obj.addr, v)
	default:
		b := randomBytes(r, r.IntN(9))
		bw := g.(stream.ByteWriter)
		return fmt.Sprintf("base writeBytes(%x)", b), stream.BaseWriteBytes(bw, b), call(t, emu, "_ZN12TWriteStream10writeBytesEPhi", obj.addr, emuclient.Bytes(b), len(b))
	}
}

func TestWriteBufferAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	n := cases(t)
	r := rand.New(rand.NewPCG(17, 18))
	for done := 0; done < n; {
		size := r.IntN(25)
		dataAddr, err := emu.Alloc(size+1, nil)
		if err != nil {
			t.Fatal(err)
		}
		obj := newEmuObject(t, emu, "_ZN12TWriteBufferC1EPhi", dataAddr, size)
		gbuf := make([]byte, size)
		g := stream.NewWriteBuffer(gbuf)
		for k := r.IntN(12) + 1; k > 0; k-- {
			done++
			desc, goErr, o := writeOp(t, r, emu, obj, "_ZN12TWriteBuffer", g, false)
			if errText(goErr) != o.ThrownText() {
				t.Fatalf("size %d %s: erro Go %q, exceção original %q", size, desc, errText(goErr), o.ThrownText())
			}
			if _, _, pos := obj.fields(t); pos != g.Position() {
				t.Fatalf("size %d %s: posição Go %d, original %d", size, desc, g.Position(), pos)
			}
		}
		got, err := emu.Read(dataAddr, size)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, gbuf) { // inclusive escritas parciais das versões-base
			t.Fatalf("size %d: buffer Go %x, original %x", size, gbuf, got)
		}
	}
}

func TestDynamicWriteBufferAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	n := cases(t)
	r := rand.New(rand.NewPCG(19, 20))
	for done := 0; done < n; {
		initial := int32(r.IntN(8) + 1) // 0 entra em laço infinito (QUIRK)
		obj := newEmuObject(t, emu, "_ZN19TDynamicWriteBufferC1Ei", initial)
		g := stream.NewDynamicWriteBuffer(initial)
		for k := r.IntN(12) + 1; k > 0; k-- {
			done++
			desc, goErr, o := writeOp(t, r, emu, obj, "_ZN19TDynamicWriteBuffer", g, false)
			if goErr != nil || o.Thrown != nil {
				t.Fatalf("%s: o buffer dinâmico nunca falha (Go %v, original %v)", desc, goErr, o.Thrown)
			}
			data, size, pos := obj.fields(t)
			if pos != g.Position() || size != g.Capacity() {
				t.Fatalf("%s: Go pos %d cap %d, original pos %d size %d", desc, g.Position(), g.Capacity(), pos, size)
			}
			got, err := emu.Read(data, int(pos))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, g.Bytes()) {
				t.Fatalf("%s: conteúdo difere", desc)
			}
		}
	}
}

// memFile é um arquivo em memória para o FileHandler.
type memFile struct {
	*bytes.Buffer
	closeErr error
}

func (m memFile) Close() error { return m.closeErr }

func TestLoggingAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	r := rand.New(rand.NewPCG(21, 22))
	if err := emu.Restore("_Z5errorPcz"); err != nil { // usa o error() original
		t.Fatal(err)
	}
	stdoutOf := func(o emuclient.Result) string {
		var b strings.Builder
		for _, out := range o.Output {
			if out[0] == "stdout" {
				b.WriteString(out[1])
			}
		}
		return b.String()
	}
	texts := func() string {
		return randFrom(r, alphaMixed+latin1+"%\n ", []int{10, 100, 1022, 1023, 1024, 3000}[r.IntN(6)])
	}

	t.Run("sem função: stdout, truncado em 1023", func(t *testing.T) {
		for i := 0; i < 200; i++ {
			s, level := texts(), r.Int32N(10)
			var out bytes.Buffer
			l := &logging.Logger{Stdout: &out}
			l.Print(level, s)
			if o := call(t, emu, "_Z5printiPcz", level, emuclient.Str("%s"), emuclient.Str(s)); stdoutOf(o) != out.String() {
				t.Fatalf("print len %d: Go len %d, original len %d", len(s), out.Len(), len(stdoutOf(o)))
			}
			out.Reset()
			l.Error(s)
			if o := call(t, emu, "_Z5errorPcz", emuclient.Str("%s"), emuclient.Str(s)); stdoutOf(o) != out.String() {
				t.Fatalf("error len %d: Go len %d, original len %d", len(s), out.Len(), len(stdoutOf(o)))
			}
		}
	})

	t.Run("com função instalada", func(t *testing.T) {
		call(t, emu, "_Z16SetPrintFunctionPFviPcE", emuclient.Callback(2, false, true))
		call(t, emu, "_Z16SetErrorFunctionPFvPcE", emuclient.Callback(1, true))
		defer func() { // devolve o padrão (stdout) mesmo se o subteste falhar
			call(t, emu, "_Z16SetPrintFunctionPFviPcE", 0)
			call(t, emu, "_Z16SetErrorFunctionPFvPcE", 0)
		}()
		for i := 0; i < 200; i++ {
			s, level := texts(), r.Int32N(1000)-500
			var gotLevel int32
			var gotPrint, gotErr string
			l := &logging.Logger{
				PrintFunc: func(lv int32, txt string) { gotLevel, gotPrint = lv, txt },
				ErrorFunc: func(txt string) { gotErr = txt },
			}
			l.Print(level, s)
			o := call(t, emu, "_Z5printiPcz", level, emuclient.Str("%s"), emuclient.Str(s))
			// o nível chega como uint32 cru no JSON; int32(float64) fora da faixa é indefinido em Go
			if len(o.Callbacks) != 1 || int32(uint32(o.Callbacks[0][0].(float64))) != gotLevel || o.CallbackString(0, 1) != gotPrint {
				t.Fatalf("print(%d, len %d): callbacks %v", level, len(s), o.Callbacks)
			}
			l.Error(s)
			o = call(t, emu, "_Z5errorPcz", emuclient.Str("%s"), emuclient.Str(s))
			if len(o.Callbacks) != 1 || o.CallbackString(0, 0) != gotErr {
				t.Fatal("error: callback difere")
			}
		}
	})

	t.Run("LogfileHandler", func(t *testing.T) {
		const path = "/game/log/game.log"
		var file bytes.Buffer
		var errOut bytes.Buffer
		h := &logging.FileHandler{Errors: &logging.Logger{Stdout: &errOut}}
		closeErr := error(nil)
		h.Open = func(string) (io.WriteCloser, error) { return memFile{&file, closeErr}, nil }

		// caminho vazio: nada acontece
		call(t, emu, "_Z14LogfileHandleriPc", 1, emuclient.Str("x"))
		h.Print(1, "x")
		if st, _ := emu.OSGet(); len(st.Files) != 0 || file.Len() != 0 {
			t.Fatal("com StandardLogfile vazio nada deveria ser gravado")
		}

		if err := emu.WriteGlobalBytes("StandardLogfile", []byte(path+"\x00")); err != nil {
			t.Fatal(err)
		}
		h.Path = path
		for i := 0; i < 100; i++ {
			s := randFrom(r, alphaMixed+latin1+"\n", 80)
			if r.IntN(2) == 0 {
				call(t, emu, "_Z14LogfileHandleriPc", r.Int32N(5), emuclient.Str(s))
				h.Print(0, s)
			} else {
				call(t, emu, "_Z14LogfileHandlerPc", emuclient.Str(s))
				h.Error(s)
			}
		}
		st, err := emu.OSGet()
		if err != nil {
			t.Fatal(err)
		}
		if st.Files[path] != fmt.Sprintf("%x", file.Bytes()) {
			t.Fatal("conteúdo do arquivo de log difere")
		}

		// falha ao fechar: mensagem com o errno, pelo error() original
		if err := emu.OS(map[string]any{"fclose_errno": 5}); err != nil {
			t.Fatal(err)
		}
		closeErr = syscall.Errno(5)
		o := call(t, emu, "_Z14LogfileHandlerPc", emuclient.Str("y"))
		h.Error("y")
		if stdoutOf(o) != errOut.String() {
			t.Fatalf("erro ao fechar: Go %q, original %q", errOut.String(), stdoutOf(o))
		}
		emu.OS(map[string]any{"fclose_errno": nil})
	})
}

func TestFilesAndMailAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	r := rand.New(rand.NewPCG(23, 24))

	t.Run("FileExists", func(t *testing.T) {
		emu.OS(map[string]any{"files": map[string]any{"/game/dat/map.dat": ""}})
		for _, c := range []struct {
			path   string
			errno  any
			goStat error
		}{
			{"/game/dat/map.dat", nil, nil},
			{"/game/dat/nada", nil, fs.ErrNotExist},
			{"/game/dat/map.dat", 13, syscall.Errno(13)}, // EACCES: registrado
			{"/x", 20, syscall.Errno(20)},                // ENOTDIR
		} {
			emu.OS(map[string]any{"stat_errno": c.errno})
			o := call(t, emu, "_Z10FileExistsPc", emuclient.Str(c.path))
			var log collectErrors
			got := fsutil.StatResult(c.goStat, &log)
			if got != (o.EAX != 0) {
				t.Fatalf("%s errno %v: Go %v, original %d", c.path, c.errno, got, o.EAX)
			}
			sameErrors(t, "FileExists", o.Errors(), log.errs()...)
		}
		emu.OS(map[string]any{"stat_errno": nil})
	})

	t.Run("TreatAllFiles", func(t *testing.T) {
		exts := []string{".mon", ".npc", ".sec", "", "x"}
		for i := 0; i < 300; i++ {
			dir := fmt.Sprintf("/game/d%d", i)
			ext := exts[r.IntN(len(exts))]
			var names []string
			for k := r.IntN(12); k > 0; k-- {
				name := randFrom(r, "abc.monpcsx", 12)
				if r.IntN(3) == 0 {
					name = randFrom(r, alphaLower, 8) + ext
				}
				if name != "" {
					names = append(names, name)
				}
			}
			emu.OS(map[string]any{"dirs": map[string]any{dir: names}})
			o := call(t, emu, "_Z13TreatAllFilesPcS_PFvS_S_S_E", emuclient.Str(dir), emuclient.Str(ext), emuclient.Callback(3, true, true, true))
			want := fsutil.MatchingFiles(names, ext)
			if len(o.Callbacks) != len(want) {
				t.Fatalf("names %q ext %q: Go %q, original %v", names, ext, want, o.Callbacks)
			}
			for k, base := range want {
				if o.CallbackString(k, 0) != dir || o.CallbackString(k, 1) != base || o.CallbackString(k, 2) != ext {
					t.Fatalf("names %q ext %q: chamada %d Go (%s,%s,%s), original %v", names, ext, k, dir, base, ext, o.Callbacks[k])
				}
			}
		}
		// diretório que não existe: nenhum callback
		if o := call(t, emu, "_Z13TreatAllFilesPcS_PFvS_S_S_E", emuclient.Str("/nao"), emuclient.Str(".mon"), emuclient.Callback(3, true, true, true)); len(o.Callbacks) != 0 {
			t.Fatal("diretório inexistente chamou o callback")
		}
	})

	t.Run("SendMail", func(t *testing.T) {
		// sem o sendmail: mensagem de erro
		emu.OS(map[string]any{"clear": true})
		o := call(t, emu, "_Z8SendMailPcS_S_", emuclient.Str("a@b"), emuclient.Str("s"), emuclient.Str("b"))
		sameErrors(t, "SendMail sem mailer", o.Errors(), errors.New(mail.MissingMailerError()))

		emu.OS(map[string]any{"files": map[string]any{mail.Mailer: ""}})
		for i := 0; i < 100; i++ {
			to := randFrom(r, alphaLower+"@.", 20)
			subject := randFrom(r, alphaMixed+latin1+" ", 30)
			body := randFrom(r, alphaMixed+latin1+" \n", 300)
			// processo pai: o que é escrito no pipe
			emu.OS(map[string]any{"clear": true, "fork_result": 4242, "files": map[string]any{mail.Mailer: ""}})
			call(t, emu, "_Z8SendMailPcS_S_", emuclient.Str(to), emuclient.Str(subject), emuclient.Str(body))
			st, _ := emu.OSGet()
			if st.Writes["11"] != fmt.Sprintf("%x", mail.Message(to, subject, body)) {
				t.Fatalf("mensagem difere para to=%q subject=%q", to, subject)
			}
			// processo filho: o argv do sendmail
			emu.OS(map[string]any{"clear": true, "fork_result": 0, "files": map[string]any{mail.Mailer: ""}})
			o := call(t, emu, "_Z8SendMailPcS_S_", emuclient.Str(to), emuclient.Str(subject), emuclient.Str(body))
			st, _ = emu.OSGet()
			if len(st.Execs) != 1 || strings.Join(st.Execs[0][1:], "|") != strings.Join(mail.Args(to), "|") || o.Exit == nil || *o.Exit != 0 {
				t.Fatalf("filho: execs %v exit %v, Go %v", st.Execs, o.Exit, mail.Args(to))
			}
		}
	})
}

type collectErrors struct{ msgs []string }

func (c *collectErrors) Error(text string) { c.msgs = append(c.msgs, text) }

func (c *collectErrors) errs() []error {
	var out []error
	for _, m := range c.msgs {
		out = append(out, errors.New(m))
	}
	return out
}
