package script

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

// Sistema de arquivos em memória para os testes.
type memFS map[string]string

func (fs memFS) env(logs *[]string) Env {
	return Env{
		Open: func(path string) (io.ReadCloser, error) {
			s, ok := fs[path]
			if !ok {
				return nil, errors.New("not found")
			}
			return io.NopCloser(bytes.NewReader([]byte(s))), nil
		},
		Log:      func(t string) { *logs = append(*logs, t) },
		Describe: func(error) (int, string) { return 2, "No such file or directory" },
	}
}

func tokens(t *testing.T, fs memFS, name string) ([]string, error) {
	var logs []string
	r := NewReader(fs.env(&logs))
	var out []string
	err := Catch(func() {
		r.Open(name)
		for {
			r.NextToken()
			switch r.Token() {
			case EndOfFile:
				return
			case Identifier:
				out = append(out, "id:"+r.RawText())
			case Number:
				out = append(out, "num:"+itoa(r.RawNumber()))
			case String:
				out = append(out, "str:"+r.RawText())
			case Bytes:
				out = append(out, "bytes:"+string(r.GetBytesequence()))
			case Coordinate:
				x, y, z := r.RawCoordinate()
				out = append(out, "coord:"+itoa(x)+","+itoa(y)+","+itoa(z))
			case Special:
				out = append(out, "sp:"+string(r.RawSpecial()))
			}
		}
	})
	return out, err
}

func itoa(v int32) string {
	if v < 0 {
		return "-" + itoa(-v)
	}
	if v < 10 {
		return string(rune('0' + v))
	}
	return itoa(v/10) + string(rune('0'+v%10))
}

func TestTokens(t *testing.T) {
	fs := memFS{"/d/a.dat": "# comentário\nName = \"Rat \\\"x\\\"\\n\" 12 -3 1-2-30 [32000,-1,7] <= <> >= -> < > - ; [x\n"}
	got, err := tokens(t, fs, "/d/a.dat")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"id:Name", "sp:=", "str:Rat \"x\"\n", "num:12", "sp:-", "num:3",
		"bytes:\x01\x02\x1e", "coord:32000,-1,7", "sp:L", "sp:N", "sp:G", "sp:I",
		"sp:<", "sp:>", "sp:-", "sp:;", "sp:[", "id:x"}
	if len(got) != len(want) {
		t.Fatalf("got %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("token %d = %q, esperado %q (todos: %q)", i, got[i], want[i], got)
		}
	}
}

func TestIncludeRelative(t *testing.T) {
	fs := memFS{"/d/main.dat": "a @\"sub/inc.dat\" b", "/d/sub/inc.dat": "x @\"deep.dat\" y", "/d/sub/deep.dat": "z"}
	got, err := tokens(t, fs, "/d/main.dat")
	if err != nil || len(got) != 5 || got[2] != "id:z" || got[4] != "id:b" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestErrors(t *testing.T) {
	cases := []struct{ src, want string }{
		{"\"aberta", `error in script-file "a.dat", line 1: unexpected end of file`},
		{"\n\n[1,x]", `error in script-file "a.dat", line 3: syntax error`},
		{"abcdefghijabcdefghijabcdefghij", `error in script-file "a.dat", line 1: identifier too long`}, // 30: QUIRK
		{"@x", `error in script-file "a.dat", line 1: syntax error`},
	}
	for _, c := range cases {
		_, err := tokens(t, memFS{"/d/a.dat": c.src}, "/d/a.dat")
		if err == nil || err.Error() != c.want {
			t.Errorf("%q: erro %v, esperado %q", c.src, err, c.want)
		}
	}
	if got, err := tokens(t, memFS{"/d/a.dat": "abcdefghijabcdefghijabcdefghi"}, "/d/a.dat"); err != nil || len(got) != 1 {
		t.Fatalf("29 caracteres deveria caber: %v", err)
	}
}

func TestRecursionAndMissingFile(t *testing.T) {
	fs := memFS{"/d/a.dat": "@\"a.dat\""}
	if _, err := tokens(t, fs, "/d/a.dat"); err == nil || err.Error() != "Recursion depth too high" {
		t.Fatalf("recursão: %v", err)
	}
	var logs []string
	r := NewReader(memFS{}.env(&logs))
	err := Catch(func() { r.Open("/nao/existe") })
	if err == nil || err.Error() != "Cannot open script-file" || len(logs) != 2 ||
		logs[1] != "Fehler 2: No such file or directory.\n" || r.Depth() != -1 {
		t.Fatalf("arquivo inexistente: %v %q depth=%d", err, logs, r.Depth())
	}
}

func TestReadHelpers(t *testing.T) {
	var logs []string
	r := NewReader(memFS{"/a": "Hello - 5 7 \"s\" = [1,2,3] 9-8"}.env(&logs))
	err := Catch(func() {
		r.Open("/a")
		if id := r.ReadIdentifier(); id != "hello" {
			t.Errorf("ReadIdentifier = %q", id)
		}
		if n := r.ReadNumber(); n != -5 {
			t.Errorf("ReadNumber com '-' = %d", n)
		}
		if n := r.ReadNumber(); n != 7 {
			t.Errorf("ReadNumber = %d", n)
		}
		if s := r.ReadString(); s != "s" {
			t.Errorf("ReadString = %q", s)
		}
		r.ReadSymbol('=')
		if x, y, z := r.ReadCoordinate(); x != 1 || y != 2 || z != 3 {
			t.Errorf("ReadCoordinate = %d,%d,%d", x, y, z)
		}
		if b := r.ReadBytesequence(); string(b) != "\x09\x08" {
			t.Errorf("ReadBytesequence = %v", b)
		}
		r.ReadString() // fim do arquivo: erro
	})
	if err == nil || err.Error() != `error in script-file "a", line 1: string expected` {
		t.Fatalf("erro final: %v", err)
	}
}
