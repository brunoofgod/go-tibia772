package fsutil

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"syscall"
	"testing"
)

type collect struct{ msgs []string }

func (c *collect) Error(text string) { c.msgs = append(c.msgs, text) }

func TestFileExists(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.txt")
	os.WriteFile(p, nil, 0o644)
	var log collect
	if !FileExists(p, &log) || FileExists(filepath.Join(dir, "b"), &log) || len(log.msgs) != 0 {
		t.Fatalf("FileExists: %v", log.msgs)
	}
	if StatResult(syscall.Errno(13), &log) || log.msgs[0] != "FileExists: Unerwarteter Fehlercode 13.\n" {
		t.Fatalf("errno 13: %v", log.msgs)
	}
}

func TestMatchingFiles(t *testing.T) {
	got := MatchingFiles([]string{"rat.mon", "x.npc", ".mon", "demon.mon", "a.monx", "mon"}, ".mon")
	if !reflect.DeepEqual(got, []string{"rat", "demon"}) { // conferido no original
		t.Fatalf("got %v", got)
	}
}

func TestTreatAllFiles(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"rat.mon", "orc.mon", "x.npc"} {
		os.WriteFile(filepath.Join(dir, n), nil, 0o644)
	}
	var names []string
	TreatAllFiles(dir, ".mon", func(d, name, ext string) {
		if d != dir || ext != ".mon" {
			t.Fatalf("args %q %q", d, ext)
		}
		names = append(names, name)
	})
	sort.Strings(names) // a ordem é a do diretório
	if !reflect.DeepEqual(names, []string{"orc", "rat"}) {
		t.Fatalf("got %v", names)
	}
	TreatAllFiles(filepath.Join(dir, "nao-existe"), ".mon", func(string, string, string) { t.Fatal("não devia chamar") })
}
