package shm

import (
	"bytes"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/platform/logging"
)

type nopSem struct{}

func (nopSem) Down() {}
func (nopSem) Up()   {}

// O ciclo do servidor e do monitor sobre a memória local: o servidor cria
// e zera, o monitor liga e lê o mesmo bloco, e o fim apaga o segmento.
func TestLocalServerAndMonitor(t *testing.T) {
	sys := &LocalSysV{}
	var out bytes.Buffer
	lg := &logging.Logger{}
	srv := &SHM{Sys: sys, Key: 42, DebugLevel: func() int32 { return 2 }, Mutex: nopSem{}, Stdout: &out,
		Logger: lg, Log: func(string, string) {}, Error: func(string) {}}
	if err := srv.InitSHM(false); err != nil {
		t.Fatal(err)
	}
	if lg.PrintFunc == nil || lg.ErrorFunc == nil {
		t.Fatal("as saídas não foram instaladas")
	}
	srv.StartGame()
	srv.IncrementPlayersOnline()
	lg.Print(1, "hello")
	mon := &SHM{Sys: sys, Key: 42, Stdout: &out}
	if err := mon.InitSHMExtern(false); err != nil {
		t.Fatal(err)
	}
	if !mon.LoginAllowed() || mon.GetPlayersOnline() != 1 || mon.GetPrintlogPosition() != 2 {
		t.Fatalf("o monitor não vê o servidor: %v %d %d", mon.LoginAllowed(), mon.GetPlayersOnline(), mon.GetPrintlogPosition())
	}
	if got := string(bytes.TrimRight(mon.GetPrintlogLine(1), "\x00")); got != "hello\n" {
		t.Fatalf("linha %q", got)
	}
	cmd := "shutdown"
	mon.SetCommand(1, &cmd)
	if srv.GetCommand() != 1 {
		t.Fatal("o servidor não vê o comando")
	}
	mon.ExitSHMExtern()
	srv.ExitSHM()
	if id, _ := sys.Get(42, 0, 0); id != -1 {
		t.Fatal("o segmento não foi apagado")
	}
	// criar de novo com o segmento sobrando: apaga e cria
	if _, errno := sys.Get(42, Size, ipcCreat); errno != 0 {
		t.Fatal(errno)
	}
	if err := srv.InitSHM(false); err != nil {
		t.Fatal(err)
	}
}
