package gameclock

import (
	"testing"
	"time"
)

// Testes de unidade com valores conferidos no binário original via
// tools/emu. A prova completa (L2) está em test/differential.

type fixedClock struct{ t time.Time }

func (f fixedClock) Now() time.Time { return f.t }

func at(h, m, s int) *Clock {
	return NewClock(fixedClock{time.Date(2006, 5, 18, h, m, s, 0, time.UTC)}, time.UTC)
}

func TestGameTime(t *testing.T) {
	cases := []struct{ realMin, realSec, h, m int32 }{
		{0, 0, 0, 0},
		{0, 2, 0, 0},     // 2 s = 0,8 min do jogo
		{0, 3, 0, 1},     // 3 s = 1,2 min
		{2, 29, 0, 59},   // 149 s
		{2, 30, 1, 0},    // 150 s = 1 h do jogo
		{25, 0, 10, 0},   // observado no original às 15:25:00
		{59, 59, 23, 59}, // 3599 s
	}
	for _, c := range cases {
		h, m := at(15, int(c.realMin), int(c.realSec)).GameTime()
		if h != c.h || m != c.m {
			t.Errorf("real xx:%02d:%02d → %02d:%02d, esperado %02d:%02d", c.realMin, c.realSec, h, m, c.h, c.m)
		}
	}
}

func TestAmbientLightAt(t *testing.T) {
	cases := []struct{ h, m, b, c int32 }{
		{0, 0, 51, 215}, {0, 59, 51, 215},
		{1, 0, 102, 215}, {1, 59, 102, 215},
		{2, 0, 153, 173}, {2, 59, 153, 173},
		{3, 0, 204, 173}, {3, 59, 204, 173},
		{4, 0, 255, 215}, {10, 0, 255, 215}, {20, 0, 255, 215},
		{20, 1, 204, 208}, {21, 0, 204, 208},
		{21, 1, 153, 208}, {22, 0, 153, 208},
		{22, 1, 102, 215}, {23, 0, 102, 215},
		{23, 1, 51, 215}, {23, 59, 51, 215},
	}
	for _, c := range cases {
		b, col := AmbientLightAt(c.h, c.m)
		if b != c.b || col != c.c {
			t.Errorf("%02d:%02d → (%d,%d), esperado (%d,%d)", c.h, c.m, b, col, c.b, c.c)
		}
	}
}

func TestDateQuirks(t *testing.T) {
	// Valores observados no original: 2006-05-18 15:25 UTC → (1898, 4, 15).
	y, cyc, d := at(15, 25, 0).Date()
	if y != 1898 || cyc != 4 || d != 15 {
		t.Fatalf("Date = (%d,%d,%d), esperado (1898,4,15)", y, cyc, d)
	}
	// "year" usa UTC; "cycle" e "day" usam o fuso do servidor.
	c := NewClock(fixedClock{time.Date(2006, 5, 18, 23, 30, 0, 0, time.UTC)}, time.FixedZone("UTC+2", 7200))
	y, cyc, d = c.Date()
	if y != 1898 || cyc != 5 || d != 1 {
		t.Fatalf("com fuso +2: Date = (%d,%d,%d), esperado (1898,5,1)", y, cyc, d)
	}
}

func TestRoundAt(t *testing.T) {
	c := at(15, 25, 0)
	c.SetRound(1000)
	if got := c.RoundAt(16, 0); got != 3100 { // observado no original
		t.Fatalf("RoundAt(16,0) = %d, esperado 3100", got)
	}
	if got := c.RoundAt(15, 25); got != 1000 {
		t.Fatalf("RoundAt(agora) = %d, esperado 1000", got)
	}
	if got := c.RoundAt(15, 24); got != 1000+86400-60 { // já passou: amanhã
		t.Fatalf("RoundAt(15,24) = %d", got)
	}
	c.SetRound(0xFFFFFFF0) // overflow sem sinal como no original
	if got := c.RoundAt(15, 26); got != 0xFFFFFFF0+60-(1<<32) {
		t.Fatalf("RoundAt com overflow = %#x", got)
	}
}

func TestNextMinuteRound(t *testing.T) {
	c := at(15, 25, 0)
	c.SetRound(1000)
	if got := c.NextMinuteRound(); got != 1090 { // observado no original
		t.Fatalf("NextMinuteRound às :00 = %d, esperado 1090", got)
	}
	c = at(15, 25, 59)
	c.SetRound(1000)
	if got := c.NextMinuteRound(); got != 1031 {
		t.Fatalf("NextMinuteRound às :59 = %d, esperado 1031", got)
	}
}

func TestY2038Wrap(t *testing.T) {
	// time_t de 32 bits: 2038-01-19 03:14:08 UTC vira 1901-12-13 20:45:52.
	c := NewClock(fixedClock{time.Date(2038, 1, 19, 3, 14, 8, 0, time.UTC)}, time.UTC)
	if h, m := c.RealTime(); h != 20 || m != 45 {
		t.Fatalf("RealTime depois de 2038 = %02d:%02d, esperado 20:45", h, m)
	}
}
