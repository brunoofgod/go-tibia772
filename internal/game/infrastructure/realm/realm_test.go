package realm

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/platform/logging"
)

// O boot dos módulos de dados sobre o mundo sintético (test/fixtures/world),
// numa cópia (o mapa grava e a troca apaga em SAVEPATH).

type capture struct {
	mu           sync.Mutex
	prints, errs []string
}

func (c *capture) logger() *logging.Logger {
	return &logging.Logger{
		PrintFunc: func(_ int32, s string) { c.mu.Lock(); c.prints = append(c.prints, s); c.mu.Unlock() },
		ErrorFunc: func(s string) { c.mu.Lock(); c.errs = append(c.errs, s); c.mu.Unlock() },
	}
}

func copyWorld(t *testing.T) string {
	t.Helper()
	src := filepath.Join("..", "..", "..", "..", "test", "fixtures", "world")
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

func TestBootDataModules(t *testing.T) {
	t.Parallel()
	c := &capture{}
	r := New(copyWorld(t), c.logger())
	var logs []string
	r.InitLog = func(name string) { logs = append(logs, name) }
	if err := r.ReadConfig(); err != nil {
		t.Fatal(err)
	}
	if r.Config.WorldName != "Synthetica" || r.Path(r.Config.DataPath) != filepath.ToSlash(filepath.Join(r.Root, "dat")) {
		t.Fatalf("config %+v", r.Config)
	}
	for _, m := range []string{"InitStrings", "InitObjects", "InitMap", "InitInfo", "InitMoveUse", "InitMagic"} {
		if err := r.InitModule(m); err != nil {
			t.Fatalf("%s: %v (%v)", m, err, c.errs)
		}
	}
	if err := r.InitModule("InitConnections"); err != ErrNotWired {
		t.Fatalf("InitConnections: %v", err)
	}
	if !r.Store.IsOnMap(32020, 32020, 7) || r.Store.IsOnMap(31000, 31000, 7) {
		t.Fatal("o mapa não carregou")
	}
	if len(r.MoveUse.Rules[0]) != 2 || r.Magic.Circles[1].Count != 8 || len(logs) != 1 || logs[0] != "banish" {
		t.Fatalf("moveuse %d, anéis %d, logs %v", len(r.MoveUse.Rules[0]), r.Magic.Circles[1].Count, logs)
	}
	all := strings.Join(c.prints, "")
	for _, want := range []string{"Lade Sektor 1000/1000/7", "Move/Use-Datenbank mit 2/0/0/2/1 Regeln gelesen"} {
		if !strings.Contains(all, want) {
			t.Fatalf("o log não tem %q:\n%s", want, all)
		}
	}
	r.ExitModule("ExitMagic")
	r.ExitModule("ExitMoveUse")
	r.ExitMap(false)
	if len(c.errs) != 0 {
		t.Fatalf("erros: %v", c.errs)
	}
}
