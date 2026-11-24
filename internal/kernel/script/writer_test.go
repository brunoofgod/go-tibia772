package script

import (
	"io"
	"strings"
	"testing"
)

// Comportamento conferido no original via tools/emu. A prova completa (L2)
// está em test/differential/files_test.go.

type bufFile struct {
	fs   memFS
	path string
	b    strings.Builder
}

func (f *bufFile) Write(p []byte) (int, error) { return f.b.Write(p) }
func (f *bufFile) Close() error                { f.fs[f.path] = f.b.String(); return nil }

func (fs memFS) writerEnv(logs *[]string) Env {
	e := fs.env(logs)
	e.Create = func(path string) (io.WriteCloser, error) { return &bufFile{fs: fs, path: path}, nil }
	return e
}

// O que o Writer grava, o Reader lê de volta igual.
func TestWriterRoundTrip(t *testing.T) {
	fs := memFS{}
	var logs []string
	w := NewWriter(fs.writerEnv(&logs))
	text := "linha 1\n\"aspas\" e \\barra\\ \xe4"
	if err := Catch(func() {
		w.Open("/out.dat")
		w.WriteText("Name = ")
		w.WriteString(text)
		w.WriteLn()
		w.WriteText("N = ")
		w.WriteNumber(-123)
		w.WriteText(" B = ")
		w.WriteBytesequence([]byte{1, 200, 3})
		w.WriteText(" C = ")
		w.WriteCoordinate(32000, 31000, 7)
		w.WriteLn()
		w.Close()
	}); err != nil {
		t.Fatal(err)
	}
	want := "Name = \"linha 1\\n\\\"aspas\\\" e \\\\barra\\\\ \xe4\"\nN = -123 B = 1-200-3 C = [32000,31000,7]\n"
	if fs["/out.dat"] != want {
		t.Fatalf("arquivo = %q\nquer      %q", fs["/out.dat"], want)
	}

	r := NewReader(fs.env(&logs))
	if err := Catch(func() {
		r.Open("/out.dat")
		r.ReadIdentifier()
		r.ReadSymbol('=')
		if got := r.ReadString(); got != text {
			t.Errorf("ReadString = %q, quer %q", got, text)
		}
		r.ReadIdentifier()
		r.ReadSymbol('=')
		if n := r.ReadNumber(); n != -123 {
			t.Errorf("ReadNumber = %d", n)
		}
		r.ReadIdentifier()
		r.ReadSymbol('=')
		if b := r.ReadBytesequence(); string(b) != "\x01\xc8\x03" {
			t.Errorf("ReadBytesequence = %v", b)
		}
		r.ReadIdentifier()
		r.ReadSymbol('=')
		if x, y, z := r.ReadCoordinate(); x != 32000 || y != 31000 || z != 7 {
			t.Errorf("ReadCoordinate = %d,%d,%d", x, y, z)
		}
		r.Close()
	}); err != nil {
		t.Fatal(err)
	}
}

func TestWriterErrors(t *testing.T) {
	var logs []string
	w := NewWriter(memFS{}.writerEnv(&logs))
	if err := Catch(func() { w.WriteText("x") }); err == nil || err.Error() != "Cannot write text" {
		t.Fatalf("sem arquivo: %v", err)
	}
	if err := Catch(func() { w.Open("/a.dat"); w.WriteCoordinate(1, -1, 0) }); err == nil || err.Error() != "Invalid coordinates" {
		t.Fatalf("coordenada negativa: %v", err)
	}
	// QUIRK: a linha do erro é sempre 0.
	err := Catch(func() { w.WriteLn(); w.WriteLn(); w.Fail("ruim") })
	if want := `error in script-file "/a.dat", line 0: ruim`; err == nil || err.Error() != want {
		t.Fatalf("Fail = %v, quer %q", err, want)
	}
	if w.IsOpen() {
		t.Fatal("Fail deveria fechar o arquivo")
	}
}
