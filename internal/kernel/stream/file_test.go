package stream

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

// Comportamento conferido no original via tools/emu. A prova completa (L2)
// está em test/differential/files_test.go.

// memFile é um arquivo em memória mínimo para os testes.
type memFile struct {
	fs   *memFiles
	path string
	pos  int
}

type memFiles struct {
	data map[string][]byte
	logs []string
}

func (f *memFile) Read(p []byte) (int, error) {
	d := f.fs.data[f.path]
	if f.pos >= len(d) {
		return 0, io.EOF
	}
	n := copy(p, d[f.pos:])
	f.pos += n
	return n, nil
}

func (f *memFile) Write(p []byte) (int, error) {
	f.fs.data[f.path] = append(f.fs.data[f.path][:f.pos], p...)
	f.pos += len(p)
	return len(p), nil
}

func (f *memFile) Seek(off int64, whence int) (int64, error) {
	switch whence {
	case io.SeekCurrent:
		off += int64(f.pos)
	case io.SeekEnd:
		off += int64(len(f.fs.data[f.path]))
	}
	f.pos = int(off)
	return off, nil
}

func (f *memFile) Close() error { return nil }

func (m *memFiles) fs() FS {
	return FS{
		Open: func(p string) (ReadFile, error) {
			if _, ok := m.data[p]; !ok {
				return nil, errors.New("not found")
			}
			return &memFile{fs: m, path: p}, nil
		},
		Create: func(p string) (WriteFile, error) {
			m.data[p] = nil
			return &memFile{fs: m, path: p}, nil
		},
		Log: func(s string) { m.logs = append(m.logs, s) },
	}
}

func TestFileRoundTrip(t *testing.T) {
	m := &memFiles{data: map[string][]byte{}}
	w := NewFileWriter(m.fs())
	if err := w.Open("/x.bin"); err != nil {
		t.Fatal(err)
	}
	_ = w.WriteByte(7)
	_ = w.WriteWord(0x0102)
	_ = w.WriteQuad(0x03040506)
	_ = WriteString(w, "abc")
	w.Close()
	if want := []byte{7, 2, 1, 6, 5, 4, 3, 3, 0, 'a', 'b', 'c'}; !bytes.Equal(m.data["/x.bin"], want) {
		t.Fatalf("arquivo = %v, quer %v", m.data["/x.bin"], want)
	}

	r := NewFileReader(m.fs())
	if err := r.Open("/x.bin"); err != nil {
		t.Fatal(err)
	}
	b, _ := r.ReadByte()
	wd, _ := r.ReadWord()
	q, _ := r.ReadQuad()
	s, _ := ReadString(r, -1)
	if b != 7 || wd != 0x0102 || q != 0x03040506 || s != "abc" || !r.EOF() || r.Size() != 12 {
		t.Fatalf("lido %d %#x %#x %q eof=%v size=%d", b, wd, q, s, r.EOF(), r.Size())
	}
	r.Close()
}

func TestFileReadPastEndSavesCopy(t *testing.T) {
	m := &memFiles{data: map[string][]byte{"/x.bin": {1, 2}}}
	r := NewFileReader(m.fs())
	_ = r.Open("/x.bin")
	err := r.ReadBytes(make([]byte, 3))
	if want := `error in binary-file "/x.bin": Error while reading bytes.`; err == nil || err.Error() != want {
		t.Fatalf("erro = %v, quer %q", err, want)
	}
	if r.IsOpen() || !bytes.Equal(m.data["/x.bin#"], []byte{1, 2}) {
		t.Fatalf("aberto=%v cópia=%v (o original fecha e copia para <nome>#)", r.IsOpen(), m.data["/x.bin#"])
	}
	want := "TReadBinaryFile::readBytes: Fehler beim Lesen von 3 Bytes\n" +
		"# Datei: /x.bin, Position 2, R\xfcckgabewert: 2, Fehlercode: 0 (Success)\n"
	if got := strings.Join(m.logs, ""); got != want {
		t.Fatalf("logs = %q, quer %q", got, want)
	}
}

func TestFileNotOpen(t *testing.T) {
	r := NewFileReader((&memFiles{data: map[string][]byte{}}).fs())
	if err := r.Seek(0); err == nil || err.Error() != `error in binary-file "": File not open for seek.` {
		t.Fatalf("Seek = %v", err)
	}
	if err := r.Open("/nao"); err == nil || err.Error() != "Cannot open file /nao" {
		t.Fatalf("Open = %v", err)
	}
	defer func() {
		if e, ok := recover().(error); !ok || e.Error() != `error in binary-file "": File not open for eof check.` {
			t.Fatalf("EOF sem arquivo deveria entrar em pânico com o erro do original, veio %v", e)
		}
	}()
	r.EOF()
}
