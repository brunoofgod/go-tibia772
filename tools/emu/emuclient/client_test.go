package emuclient

import (
	"strings"
	"testing"
	"time"
)

// Teste ponta a ponta Go → Python → Unicorn → bin/game original.
// Pulado sem TIBIA_GAME_BIN (ex.: no CI, que não tem o binário).
func TestCallOriginalGetRealTime(t *testing.T) {
	c := StartFromEnv(t)

	now := time.Date(2006, 5, 18, 15, 25, 0, 0, time.UTC)
	if err := c.SetTime(now, 0); err != nil {
		t.Fatal(err)
	}
	r, err := c.Call("GetRealTime", Out("i32"), Out("i32"))
	if err != nil {
		t.Fatal(err)
	}
	if h, m := r.OutInt(0), r.OutInt(1); h != 15 || m != 25 {
		t.Fatalf("GetRealTime = %d:%d, esperado 15:25", h, m)
	}
	if strings.Join(r.Imports, ",") != "time,localtime" {
		t.Fatalf("imports = %v", r.Imports)
	}
}

func TestGlobalsAndErrors(t *testing.T) {
	c := StartFromEnv(t)

	if err := c.WriteGlobalU32("RoundNr", 1234); err != nil {
		t.Fatal(err)
	}
	v, err := c.ReadGlobalU32("RoundNr")
	if err != nil || v != 1234 {
		t.Fatalf("RoundNr = %d, %v", v, err)
	}
	if err := c.Reset(); err != nil {
		t.Fatal(err)
	}
	if v, _ := c.ReadGlobalU32("RoundNr"); v != 0 {
		t.Fatalf("depois do reset RoundNr = %d, esperado 0", v)
	}
	if _, err := c.Call("FuncaoQueNaoExiste"); err == nil || !strings.Contains(err.Error(), "desconhecida") {
		t.Fatalf("esperado erro de função desconhecida, veio %v", err)
	}
}
