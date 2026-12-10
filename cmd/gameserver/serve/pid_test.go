package serve

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestCleanStalePID(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "game.pid")
	for content, removed := range map[string]bool{"1": true, "1\n": true, "42": false, "0": false} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := cleanStalePID(path, 1, io.Discard); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path); os.IsNotExist(err) != removed {
			t.Fatalf("%q: removido %v, queria %v", content, !removed, removed)
		}
	}
	os.Remove(path)
	if err := cleanStalePID(path, 1, io.Discard); err != nil {
		t.Fatalf("sem o arquivo: %v", err)
	}
}
