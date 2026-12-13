package fsutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/kernel/script"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
)

// CUSTOM(fix 002): o arquivo anterior só é trocado por uma gravação completa.
func TestAtomicWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "1020-1029-08.sec")
	if err := os.WriteFile(path, []byte("antigo"), 0o644); err != nil {
		t.Fatal(err)
	}
	long := strings.Repeat("x", 20000) // passa do buffer: parte vai ao disco
	check := func(step, want string, files int) {
		t.Helper()
		got, err := os.ReadFile(path)
		if err != nil || string(got) != want {
			t.Fatalf("%s: %d bytes, %v", step, len(got), err)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != files {
			t.Fatalf("%s: %d arquivos", step, len(entries))
		}
	}

	// o processo morre no meio: não há Close
	dead := script.NewWriter(ScriptEnv(nil))
	f, err := create(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(long); err != nil {
		t.Fatal(err)
	}
	check("sem Close", "antigo", 2)
	_ = f.f.Close() // só para o Windows poder reabrir o temporário

	// erro no meio do script: Fail e Destroy descartam
	for _, end := range []func(){
		func() { _ = script.Catch(func() { dead.Fail("erro") }) },
		dead.Destroy,
	} {
		if err := script.Catch(func() { dead.Open(path); dead.WriteText(long) }); err != nil {
			t.Fatal(err)
		}
		end()
		check("script descartado", "antigo", 1)
	}

	bin := stream.NewFileWriter(BinaryFS(nil))
	if err := bin.Open(path); err != nil {
		t.Fatal(err)
	}
	if err := bin.WriteBytes([]byte(long)); err != nil {
		t.Fatal(err)
	}
	bin.Destroy()
	check("binário descartado", "antigo", 1)

	if err := script.Catch(func() { dead.Open(path); dead.WriteText(long); dead.Close() }); err != nil {
		t.Fatal(err)
	}
	check("Close", long, 1)
}
