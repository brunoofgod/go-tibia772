package differential

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"io"
	"math/rand/v2"
	"sort"
	"strings"
	"syscall"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
	"github.com/brunoofgod/go-tibia772/internal/platform/logging"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// memFS é o mesmo modelo do FakeOS do emulador (tools/emu/tibiaemu/libc.py):
// arquivos em memória, uma posição por FILE* e as mesmas falhas injetáveis.
type memFS struct {
	files       map[string][]byte
	open        map[*memHandle]bool
	fopenFail   bool
	createFail  bool // só a criação falha (EACCES), como fopen_fail_write
	fcloseErrno int  // 0 = fclose funciona
	freadErrno  int  // 0 = fread funciona
	writeLimit  map[string]int
	logs        []string
}

func newMemFS() *memFS {
	return &memFS{files: map[string][]byte{}, open: map[*memHandle]bool{}, writeLimit: map[string]int{}}
}

type memHandle struct {
	fs   *memFS
	path string
	pos  int
}

func (h *memHandle) Read(p []byte) (int, error) {
	if h.fs.freadErrno != 0 {
		return 0, syscall.Errno(h.fs.freadErrno)
	}
	data := h.fs.files[h.path]
	if h.pos >= len(data) {
		return 0, io.EOF
	}
	n := copy(p, data[h.pos:])
	h.pos += n
	return n, nil
}

func (h *memHandle) Write(p []byte) (int, error) {
	n := len(p)
	if lim, ok := h.fs.writeLimit[h.path]; ok {
		n = max(0, min(n, lim-h.pos))
	}
	data := h.fs.files[h.path]
	if end := h.pos + n; end > len(data) {
		data = append(data, make([]byte, end-len(data))...)
	}
	copy(data[h.pos:], p[:n])
	h.fs.files[h.path] = data
	h.pos += n
	if n < len(p) {
		return n, syscall.Errno(28) // ENOSPC
	}
	return n, nil
}

func (h *memHandle) Seek(off int64, whence int) (int64, error) {
	base := map[int]int{io.SeekStart: 0, io.SeekCurrent: h.pos, io.SeekEnd: len(h.fs.files[h.path])}[whence]
	if base+int(off) < 0 {
		return int64(h.pos), syscall.Errno(22)
	}
	h.pos = base + int(off)
	return int64(h.pos), nil
}

func (h *memHandle) Close() error {
	delete(h.fs.open, h)
	if h.fs.fcloseErrno != 0 {
		return syscall.Errno(h.fs.fcloseErrno)
	}
	return nil
}

func (m *memFS) openFile(path string) (*memHandle, error) {
	if _, ok := m.files[path]; !ok || m.fopenFail {
		return nil, syscall.Errno(2) // ENOENT, como o FakeOS
	}
	h := &memHandle{fs: m, path: path}
	m.open[h] = true
	return h, nil
}

func (m *memFS) createFile(path string) (*memHandle, error) {
	if m.fopenFail {
		return nil, syscall.Errno(2)
	}
	if m.createFail {
		return nil, syscall.Errno(13)
	}
	m.files[path] = []byte{}
	h := &memHandle{fs: m, path: path}
	m.open[h] = true
	return h, nil
}

func describeErrno(err error) (int, string) {
	e := logging.Errno(err)
	return e, logging.Strerror(e)
}

func (m *memFS) log(text string) { m.logs = append(m.logs, text) }

func (m *memFS) binaryFS() stream.FS {
	return stream.FS{
		Open:     func(p string) (stream.ReadFile, error) { return m.openFile(p) },
		Create:   func(p string) (stream.WriteFile, error) { return m.createFile(p) },
		Log:      m.log,
		Describe: describeErrno,
	}
}

func (m *memFS) scriptEnv() script.Env {
	return script.Env{
		Open:     func(p string) (io.ReadCloser, error) { return m.openFile(p) },
		Create:   func(p string) (io.WriteCloser, error) { return m.createFile(p) },
		Log:      m.log,
		Describe: describeErrno,
	}
}

// faults é a configuração de falhas de uma operação, nos dois lados.
type faults struct {
	fopenFail               bool
	fcloseErrno, freadErrno int
}

func (f faults) apply(t *testing.T, emu *emuclient.Client, m *memFS) {
	t.Helper()
	m.fopenFail, m.fcloseErrno, m.freadErrno = f.fopenFail, f.fcloseErrno, f.freadErrno
	var fc, fr any // nil desliga a falha no FakeOS
	if f.fcloseErrno != 0 {
		fc = f.fcloseErrno
	}
	if f.freadErrno != 0 {
		fr = f.freadErrno
	}
	// errno 0 antes de cada chamada: no fim de arquivo o fread não o muda, e o
	// Go informa 0 ("Success").
	if err := emu.OS(map[string]any{"fopen_fail": f.fopenFail, "fclose_errno": fc, "fread_errno": fr, "errno": 0}); err != nil {
		t.Fatal(err)
	}
}

// randomFaults: na maioria das operações nada falha; nas outras, uma falha.
func randomFaults(r *rand.Rand) faults {
	switch r.IntN(20) {
	case 0:
		return faults{fopenFail: true}
	case 1:
		return faults{fcloseErrno: []int{5, 28}[r.IntN(2)]}
	case 2:
		return faults{freadErrno: 5}
	}
	return faults{}
}

func (m *memFS) reset(t *testing.T, emu *emuclient.Client, files map[string][]byte, limits map[string]int) {
	t.Helper()
	m.files, m.open, m.writeLimit = map[string][]byte{}, map[*memHandle]bool{}, map[string]int{}
	hexFiles := map[string]any{}
	for k, v := range files {
		m.files[k] = append([]byte{}, v...)
		hexFiles[k] = hex.EncodeToString(v)
	}
	lim := map[string]any{}
	for k, v := range limits {
		m.writeLimit[k] = v
		lim[k] = v
	}
	if err := emu.OS(map[string]any{"clear": true, "files": hexFiles, "write_limit": lim}); err != nil {
		t.Fatal(err)
	}
}

// sameFS compara arquivos e FILE* abertos dos dois lados.
func (m *memFS) sameFS(t *testing.T, emu *emuclient.Client, where string) {
	t.Helper()
	st, err := emu.OSGet()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Files) != len(m.files) {
		t.Fatalf("%s: arquivos Go %d, original %d (%v)", where, len(m.files), len(st.Files), st.Files)
	}
	for p, h := range st.Files {
		want, _ := hex.DecodeString(h)
		if got, ok := m.files[p]; !ok || !bytes.Equal(got, want) {
			t.Fatalf("%s: arquivo %q Go %x, original %x", where, p, got, want)
		}
	}
	var open []string
	for h := range m.open {
		open = append(open, h.path)
	}
	sort.Strings(open)
	if strings.Join(open, "|") != strings.Join(st.Open, "|") {
		t.Fatalf("%s: abertos Go %v, original %v", where, open, st.Open)
	}
}

func (m *memFS) sameLogs(t *testing.T, where string, o emuclient.Result) {
	t.Helper()
	if strings.Join(m.logs, "") != strings.Join(o.Errors(), "") {
		t.Fatalf("%s: logs Go %q, original %q", where, m.logs, o.Errors())
	}
}

func randomName(r *rand.Rand, names []string) string { return names[r.IntN(len(names))] }

func randomMsg(r *rand.Rand) string {
	return randFrom(r, alphaMixed+" "+latin1, 20)
}

// Layout de TReadBinaryFile e TWriteBinaryFile: {vtable, File, Filename[4096], FileSize}.
const binFileSize = 0x100c

func TestBinaryFilesAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	r := rand.New(rand.NewPCG(41, 42))
	scenarios, opsPer := 700, 40
	if testing.Short() {
		scenarios = 60
	}
	readNames := []string{"/b/a.bin", "/b/b.bin", "/b/none.bin", "/b/w.bin", "/b/a.bin#"}
	writeNames := []string{"/b/w.bin", "/b/a.bin", "/b/novo.bin"}
	m := newMemFS()
	ops, failures := 0, 0
	for sc := 0; sc < scenarios; sc++ {
		files := map[string][]byte{"/b/a.bin": randomBytes(r, r.IntN(40)), "/b/b.bin": randomBytes(r, r.IntN(6))}
		limits := map[string]int{}
		if r.IntN(3) == 0 {
			limits[randomName(r, writeNames)] = r.IntN(30)
		}
		if r.IntN(8) == 0 {
			limits["/b/a.bin#"] = r.IntN(10)
		}
		m.reset(t, emu, files, limits)

		robj, err := emu.Alloc(binFileSize, nil)
		if err != nil {
			t.Fatal(err)
		}
		wobj, err := emu.Alloc(binFileSize, nil)
		if err != nil {
			t.Fatal(err)
		}
		call(t, emu, "_ZN15TReadBinaryFileC1Ev", robj)
		call(t, emu, "_ZN16TWriteBinaryFileC1Ev", wobj)
		gr, gw := stream.NewFileReader(m.binaryFS()), stream.NewFileWriter(m.binaryFS())

		// step executa a mesma operação nos dois lados e compara exceção, logs
		// e sistema de arquivos; devolve o resultado do original.
		step := func(desc, fn string, args []any, goFn func() error) emuclient.Result {
			t.Helper()
			ops++
			randomFaults(r).apply(t, emu, m)
			m.logs = m.logs[:0]
			o := call(t, emu, fn, args...)
			gerr := goFn()
			where := fmt.Sprintf("cenário %d %s", sc, desc)
			if errText(gerr) != o.ThrownText() {
				t.Fatalf("%s: erro Go %q, original %q", where, errText(gerr), o.ThrownText())
			}
			if gerr != nil {
				failures++
			}
			m.sameLogs(t, where, o)
			m.sameFS(t, emu, where)
			return o
		}

		for k := 0; k < opsPer; k++ {
			if r.IntN(2) == 0 { // leitor
				op := r.IntN(14)
				if !gr.IsOpen() && (op >= 1 && op <= 6 || op == 13) { // sem arquivo, o original usa FILE* nulo
					op = 0
				}
				switch op {
				case 0:
					name := randomName(r, readNames)
					step("read.open "+name, "_ZN15TReadBinaryFile4openEPc", []any{robj, emuclient.Str(name)}, func() error { return gr.Open(name) })
				case 1:
					step("read.close", "_ZN15TReadBinaryFile5closeEv", []any{robj}, func() error { gr.Close(); return nil })
				case 2:
					var got int32
					o := step("getSize", "_ZN15TReadBinaryFile7getSizeEv", []any{robj}, func() error { got = gr.Size(); return nil })
					if o.EAXI32 != got {
						t.Fatalf("cenário %d getSize: Go %d, original %d", sc, got, o.EAXI32)
					}
				case 3:
					var got int32
					o := step("getPosition", "_ZN15TReadBinaryFile11getPositionEv", []any{robj}, func() error { got = gr.Position(); return nil })
					if o.EAXI32 != got {
						t.Fatalf("cenário %d getPosition: Go %d, original %d", sc, got, o.EAXI32)
					}
				case 4:
					var got byte
					o := step("readByte", "_ZN15TReadBinaryFile8readByteEv", []any{robj}, func() (err error) { got, err = gr.ReadByte(); return })
					if o.Thrown == nil && byte(o.EAX) != got {
						t.Fatalf("cenário %d readByte: Go %d, original %d", sc, got, byte(o.EAX))
					}
				case 5:
					n := r.IntN(25)
					dst := make([]byte, n)
					o := step(fmt.Sprintf("readBytes(%d)", n), "_ZN15TReadBinaryFile9readBytesEPhi",
						[]any{robj, emuclient.Bytes(make([]byte, max(n, 1))), n}, func() error { return gr.ReadBytes(dst) })
					if want := o.OutBytes(0)[:n]; !bytes.Equal(dst, want) {
						t.Fatalf("cenário %d readBytes(%d): Go %x, original %x", sc, n, dst, want)
					}
				case 6:
					var got uint16
					o := step("readWord", "_ZN11TReadStream8readWordEv", []any{robj}, func() (err error) { got, err = gr.ReadWord(); return })
					if o.Thrown == nil && uint16(o.EAX) != got {
						t.Fatalf("cenário %d readWord: Go %d, original %d", sc, got, uint16(o.EAX))
					}
				case 7:
					off := int32(r.IntN(64) - 4)
					step(fmt.Sprintf("seek(%d)", off), "_ZN15TReadBinaryFile4seekEl", []any{robj, off}, func() error { return gr.Seek(off) })
				case 8:
					n := int32(r.IntN(30) - 10)
					step(fmt.Sprintf("skip(%d)", n), "_ZN15TReadBinaryFile4skipEi", []any{robj, n}, func() error { return gr.Skip(n) })
				case 9, 10:
					var got bool
					o := step("eof", "_ZN15TReadBinaryFile3eofEv", []any{robj}, func() (err error) { got, err = gr.AtEOF(); return })
					if o.Thrown == nil && (o.EAX != 0) != got {
						t.Fatalf("cenário %d eof: Go %v, original %d", sc, got, o.EAX)
					}
				case 11:
					msg := randomMsg(r)
					step("read.error", "_ZN15TReadBinaryFile5errorEPc", []any{robj, emuclient.Str(msg)}, func() error { return gr.Fail(msg) })
				case 13:
					var got uint32
					o := step("readQuad", "_ZN11TReadStream8readQuadEv", []any{robj}, func() (err error) { got, err = gr.ReadQuad(); return })
					if o.Thrown == nil && o.EAX != got {
						t.Fatalf("cenário %d readQuad: Go %d, original %d", sc, got, o.EAX)
					}
				default:
					name := randomName(r, readNames)
					step("SaveFile "+name, "_Z8SaveFilePc", []any{emuclient.Str(name)}, func() error { stream.SaveFile(m.binaryFS(), name); return nil })
				}
				continue
			}
			op := r.IntN(8)
			if !gw.IsOpen() && op >= 1 && op <= 5 {
				op = 0
			}
			switch op {
			case 0:
				name := randomName(r, writeNames)
				step("write.open "+name, "_ZN16TWriteBinaryFile4openEPc", []any{wobj, emuclient.Str(name)}, func() error { return gw.Open(name) })
			case 1:
				step("write.close", "_ZN16TWriteBinaryFile5closeEv", []any{wobj}, func() error { gw.Close(); return nil })
			case 2:
				b := byte(r.UintN(256))
				step(fmt.Sprintf("writeByte(%d)", b), "_ZN16TWriteBinaryFile9writeByteEh", []any{wobj, int(b)}, func() error { return gw.WriteByte(b) })
			case 3:
				src := randomBytes(r, r.IntN(25))
				step(fmt.Sprintf("writeBytes(%d)", len(src)), "_ZN16TWriteBinaryFile10writeBytesEPhi",
					[]any{wobj, emuclient.Bytes(append(src, 0)), len(src)}, func() error { return gw.WriteBytes(src) })
			case 4:
				v := uint16(r.UintN(65536))
				step("writeWord", "_ZN12TWriteStream9writeWordEt", []any{wobj, int(v)}, func() error { return gw.WriteWord(v) })
			case 5:
				v := r.Uint32()
				step("writeQuad", "_ZN12TWriteStream9writeQuadEm", []any{wobj, v}, func() error { return gw.WriteQuad(v) })
			default:
				msg := randomMsg(r)
				step("write.error", "_ZN16TWriteBinaryFile5errorEPc", []any{wobj, emuclient.Str(msg)}, func() error { return gw.Fail(msg) })
			}
		}
		step("~TReadBinaryFile", "_ZN15TReadBinaryFileD1Ev", []any{robj}, func() error { gr.Destroy(); return nil })
		step("~TWriteBinaryFile", "_ZN16TWriteBinaryFileD1Ev", []any{wobj}, func() error { gw.Destroy(); return nil })
	}
	t.Logf("%d operações comparadas em %d cenários (%d com erro)", ops, scenarios, failures)
	if !testing.Short() && (ops < 25000 || failures < 2000) {
		t.Fatalf("cobertura baixa: %d operações, %d erros", ops, failures)
	}
}

// Layout de TWriteScriptFile: {File, Filename[4096], Line}.
const wsfSize = 0x1008

func TestScriptWriterAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	r := rand.New(rand.NewPCG(43, 44))
	scenarios, opsPer := 500, 50
	if testing.Short() {
		scenarios = 40
	}
	names := []string{"/s/out.dat", "/s/sub/x.dat", "/s/" + randFrom(r, alphaLower, 40)}
	m := newMemFS()
	ops, failures := 0, 0
	for sc := 0; sc < scenarios; sc++ {
		limits := map[string]int{}
		if r.IntN(3) == 0 {
			limits[names[r.IntN(2)]] = r.IntN(200)
		}
		m.reset(t, emu, map[string][]byte{}, limits)
		obj, err := emu.Alloc(wsfSize, nil)
		if err != nil {
			t.Fatal(err)
		}
		call(t, emu, "_ZN16TWriteScriptFileC1Ev", obj)
		g := script.NewWriter(m.scriptEnv())

		step := func(desc, fn string, args []any, goFn func()) {
			t.Helper()
			ops++
			randomFaults(r).apply(t, emu, m)
			m.logs = m.logs[:0]
			o := call(t, emu, fn, append([]any{obj}, args...)...)
			gerr := script.Catch(goFn)
			where := fmt.Sprintf("cenário %d %s", sc, desc)
			if errText(gerr) != o.ThrownText() {
				t.Fatalf("%s: erro Go %q, original %q", where, errText(gerr), o.ThrownText())
			}
			if gerr != nil {
				failures++
			}
			m.sameLogs(t, where, o)
			m.sameFS(t, emu, where)
		}

		text := func() string { return randFrom(r, alphaMixed+` "\`+"\n\t-[],"+latin1, 25) }
		for k := 0; k < opsPer; k++ {
			op := r.IntN(14)
			if !g.IsOpen() && op > 2 && r.IntN(4) != 0 {
				op = 0 // sem arquivo quase tudo falha: abre na maioria das vezes
			}
			switch op {
			case 0:
				name := names[r.IntN(len(names))]
				step("open "+name, "_ZN16TWriteScriptFile4openEPc", []any{emuclient.Str(name)}, func() { g.Open(name) })
			case 1:
				step("close", "_ZN16TWriteScriptFile5closeEv", nil, func() { g.Close() })
			case 2:
				msg := randomMsg(r) + randFrom(r, alphaLower, 40)
				step("error", "_ZN16TWriteScriptFile5errorEPc", []any{emuclient.Str(msg)}, func() { g.Fail(msg) })
			case 3, 4:
				step("writeLn", "_ZN16TWriteScriptFile7writeLnEv", nil, func() { g.WriteLn() })
			case 5, 6:
				s := text()
				step(fmt.Sprintf("writeText(%q)", s), "_ZN16TWriteScriptFile9writeTextEPc", []any{emuclient.Str(s)}, func() { g.WriteText(s) })
			case 7, 8:
				s := text()
				step(fmt.Sprintf("writeString(%q)", s), "_ZN16TWriteScriptFile11writeStringEPc", []any{emuclient.Str(s)}, func() { g.WriteString(s) })
			case 9:
				n := int32(r.Uint32())
				if r.IntN(2) == 0 {
					n = int32(r.IntN(2000) - 1000)
				}
				step(fmt.Sprint("writeNumber ", n), "_ZN16TWriteScriptFile11writeNumberEi", []any{n}, func() { g.WriteNumber(n) })
			case 10, 11:
				n := r.IntN(9) - 2
				seq := randomBytes(r, max(n, 1))
				goSeq := seq[:max(n, 0)]
				step(fmt.Sprintf("writeBytesequence(%d)", n), "_ZN16TWriteScriptFile17writeBytesequenceEPhi",
					[]any{emuclient.Bytes(seq), n}, func() { g.WriteBytesequence(goSeq) })
			default:
				c := func() int32 {
					if r.IntN(10) == 0 {
						return -int32(r.IntN(100)) - 1
					}
					return int32(r.IntN(70000))
				}
				x, y, z := c(), c(), c()
				step(fmt.Sprintf("writeCoordinate(%d,%d,%d)", x, y, z), "_ZN16TWriteScriptFile15writeCoordinateEiii",
					[]any{x, y, z}, func() { g.WriteCoordinate(x, y, z) })
			}
		}
		step("~TWriteScriptFile", "_ZN16TWriteScriptFileD1Ev", nil, func() { g.Destroy() })
	}
	t.Logf("%d operações comparadas em %d cenários (%d com erro)", ops, scenarios, failures)
	if !testing.Short() && (ops < 20000 || failures < 1000) {
		t.Fatalf("cobertura baixa: %d operações, %d erros", ops, failures)
	}
}

// SaveFile com cada falha, inclusive só a criação da cópia (fopen_fail_write),
// que não cabe no teste acima: o original deixa o arquivo de origem aberto.
func TestSaveFileAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	r := rand.New(rand.NewPCG(45, 46))
	n := 400
	if testing.Short() {
		n = 60
	}
	m := newMemFS()
	for i := 0; i < n; i++ {
		files := map[string][]byte{"/b/a.bin": randomBytes(r, r.IntN(50))}
		if r.IntN(3) == 0 {
			files["/b/a.bin#"] = randomBytes(r, 5) // cópia antiga, sobrescrita
		}
		limits := map[string]int{}
		if r.IntN(4) == 0 {
			limits["/b/a.bin#"] = r.IntN(40)
		}
		m.reset(t, emu, files, limits)
		f := randomFaults(r)
		createFail := r.IntN(5) == 0
		f.apply(t, emu, m)
		m.createFail = createFail
		if err := emu.OS(map[string]any{"fopen_fail_write": createFail}); err != nil {
			t.Fatal(err)
		}
		name := []string{"/b/a.bin", "/b/a.bin", "/b/nao.bin"}[r.IntN(3)]
		m.logs = m.logs[:0]
		o := call(t, emu, "_Z8SaveFilePc", emuclient.Str(name))
		stream.SaveFile(m.binaryFS(), name)
		where := fmt.Sprintf("caso %d SaveFile(%s) %+v create=%v", i, name, f, createFail)
		m.sameLogs(t, where, o)
		st, err := emu.OSGet()
		if err != nil {
			t.Fatal(err)
		}
		// QUIRK do original, não reproduzido: sem a cópia, a origem fica aberta.
		leaked := createFail && !f.fopenFail && name == "/b/a.bin"
		if want := map[bool]int{true: 1, false: 0}[leaked]; len(st.Open) != want || len(m.open) != 0 {
			t.Fatalf("%s: abertos Go %d, original %v", where, len(m.open), st.Open)
		}
		if err := emu.OS(map[string]any{"clear": true, "fopen_fail_write": false}); err != nil {
			t.Fatal(err)
		}
		m.createFail = false
		m.open = map[*memHandle]bool{}
		for p, h := range st.Files {
			want, _ := hex.DecodeString(h)
			if got := m.files[p]; !bytes.Equal(got, want) {
				t.Fatalf("%s: arquivo %q Go %x, original %x", where, p, got, want)
			}
		}
		if len(st.Files) != len(m.files) {
			t.Fatalf("%s: arquivos Go %v, original %v", where, len(m.files), len(st.Files))
		}
	}
}
