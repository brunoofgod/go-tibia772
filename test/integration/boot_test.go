package integration

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/game/infrastructure/realm"
	"github.com/brunoofgod/go-tibia772/internal/platform/logging"
)

// O boot do jogo até onde o runtime está ligado (R4a e R4b): os módulos de
// dados sobre o mundo sintético, o writer e o reader com a ponte até o
// QueryManager embutido, as ordens do writer chegando ao banco e o log em
// LOGPATH; depois o fim das threads.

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

func (c *capture) errors() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.errs...)
}

func copyWorld(t *testing.T) string {
	t.Helper()
	src := filepath.Join("..", "fixtures", "world")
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

func TestBootWriterReader(t *testing.T) {
	t.Parallel()
	b, st, qenv := newBridge(t)
	c := &capture{}
	root := copyWorld(t)
	// um patch de setor inteiro em SAVEPATH: um campo de chão de pedra
	patch := filepath.Join(root, "save", "1000-1001-07.sec")
	if err := os.WriteFile(patch, []byte("5-5: Content={101}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := realm.New(root, c.logger())
	r.QM, r.MaxPlayers = b, 900
	if err := r.ReadConfig(); err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{"InitStrings", "InitWriter", "InitReader", "InitObjects", "InitMap", "InitInfo",
		"InitMoveUse", "InitMagic", "InitCr", "InitHouses", "ApplyPatches"} {
		if err := r.InitModule(m); err != nil {
			t.Fatalf("%s: %v (%v %v)", m, err, c.errors(), qenv.errs)
		}
	}
	// as criaturas iniciais: o NPC e os dois ratos do ninho, no mapa
	if n := len(r.Nonplayers.List); n != 3 {
		t.Fatalf("%d NPCs e monstros", n)
	}
	names := map[string]int{}
	for _, np := range r.Nonplayers.List {
		c := np.Creature
		names[c.Name]++
		if c.Object == 0 || r.Registry.Get(c.ID) != c {
			t.Fatalf("%s fora do mapa ou do registro", c.Name)
		}
	}
	if names["Guide Synth"] != 1 || names["a rat"] != 2 {
		t.Fatalf("criaturas %v", names)
	}
	if len(r.Homes.Homes) != 1 || r.Homes.Homes[0].ActMonsters != 2 {
		t.Fatalf("ninhos %+v", r.Homes.Homes)
	}
	// a casa no registro e no QueryManager
	if len(r.Houses.Houses) != 1 || r.Houses.Houses[0].Name != "Synthetic Cottage" {
		t.Fatalf("casas %+v", r.Houses.Houses)
	}
	if hs, _ := st.Houses("Synthetica"); len(hs) != 1 || hs[0].Town != "Synthtown" {
		t.Fatalf("casas no banco %+v", hs)
	}
	// o patch foi aplicado e apagado
	if top := r.Store.FirstObject(32005, 32037, 7); top == 0 || r.Store.Type(top).ID() != 101 {
		t.Fatal("o patch não foi aplicado")
	}
	if _, err := os.Stat(patch); !os.IsNotExist(err) {
		t.Fatal("o patch não foi apagado")
	}
	if r.Races.Data[2].Name != "rat" {
		t.Fatal("raças")
	}
	game := "game"
	r.Protocol.InitLog(&game)
	r.Writer.Queues.KillStatisticsOrder(1, []string{"rat"}, []int32{2}, []int32{0})
	amy, _ := st.CharacterByName("Amy Synth")
	amy.Online = true
	st.SaveCharacter(amy)
	r.Writer.Queues.DecrementIsOnlineOrder(amy.ID)
	r.Protocol.Log(&game, "Synthetica sobe.\n")
	r.ExitModule("ExitReader")
	r.ExitModule("ExitWriter") // processa as ordens que faltam e espera as threads
	if a, _ := st.CharacterByID(amy.ID); a.Online {
		t.Fatal("a ordem DecrementIsOnline não chegou ao banco")
	}
	deadline := time.Now().Add(5 * time.Second)
	var log []byte
	for time.Now().Before(deadline) {
		log, _ = os.ReadFile(filepath.Join(r.Path(r.Config.LogPath), "game.log"))
		if strings.Contains(string(log), "Synthetica sobe.") {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !strings.Contains(string(log), "game.log - gestartet") || !strings.Contains(string(log), "Synthetica sobe.") {
		t.Fatalf("game.log: %q", log)
	}
	if e := c.errors(); len(e) != 0 || len(qenv.errs) != 0 {
		t.Fatalf("erros: %v %v", e, qenv.errs)
	}
}
