// Package differential contém os testes L2: cada função Go é comparada com
// a função original do bin/game executada no emulador (tools/emu), com
// entradas geradas. Sem TIBIA_GAME_BIN os testes são pulados.
package differential

import (
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/gameclock"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

type fixedClock struct{ t time.Time }

func (f fixedClock) Now() time.Time { return f.t }

// Fusos usados nos casos (deslocamento em segundos), incluindo meia hora.
var tzOffsets = []int{0, 3600, 7200, -10800, 19800, -34200}

// cases devolve quantos casos gerar: 10.000 (mínimo do L2), ou 300 com -short.
func cases(t *testing.T) int {
	if testing.Short() {
		return 300
	}
	return 10000
}

// clockCase é um instante e um fuso gerados de forma determinística.
type clockCase struct {
	now time.Time
	tz  int
}

func (c clockCase) String() string {
	return fmt.Sprintf("%s tz=%+d", c.now.UTC().Format(time.RFC3339), c.tz)
}

func genCase(r *rand.Rand, i int) clockCase {
	tz := tzOffsets[r.IntN(len(tzOffsets))]
	var unix int64
	switch i % 4 {
	case 0: // qualquer instante entre 2001 e 2037
		unix = 978307200 + r.Int64N(2145916800-978307200)
	case 1: // perto de uma virada de hora (onde o dia do jogo recomeça)
		unix = 1147953600 + int64(r.IntN(2000))*3600 + int64(r.IntN(5)) - 2
	case 2: // perto da meia-noite local e da virada da semana
		unix = 1147953600 + int64(r.IntN(2000))*86400 - int64(tz) + int64(r.IntN(121)) - 60
	default: // perto de cada degrau de luz (minutos 0–4 de qualquer hora)
		unix = 1147953600 + int64(r.IntN(20000))*60 + int64(r.IntN(60))
	}
	return clockCase{time.Unix(unix, 0).UTC(), tz}
}

func setup(t *testing.T, emu *emuclient.Client, c clockCase) *gameclock.Clock {
	t.Helper()
	if err := emu.SetTime(c.now, c.tz); err != nil {
		t.Fatal(err)
	}
	return gameclock.NewClock(fixedClock{c.now}, time.FixedZone("tz", c.tz))
}

func call(t *testing.T, emu *emuclient.Client, fn string, args ...any) emuclient.Result {
	t.Helper()
	stopIfAborted(t)
	r, err := emu.Call(fn, args...)
	if err != nil {
		t.Fatalf("%s: %v", fn, err)
	}
	return r
}

func TestGameclockAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	emu := emuclient.StartFromEnv(t)
	n := cases(t)
	r := rand.New(rand.NewPCG(1, 2))
	i32 := emuclient.Out("i32")

	t.Run("GetRealTime=Clock.RealTime", func(t *testing.T) {
		for i := 0; i < n; i++ {
			c := genCase(r, i)
			g := setup(t, emu, c)
			o := call(t, emu, "GetRealTime", i32, i32)
			h, m := g.RealTime()
			if int64(h) != o.OutInt(0) || int64(m) != o.OutInt(1) {
				t.Fatalf("%v: Go %d:%d, original %d:%d", c, h, m, o.OutInt(0), o.OutInt(1))
			}
		}
	})

	t.Run("GetTime=Clock.GameTime", func(t *testing.T) {
		for i := 0; i < n; i++ {
			c := genCase(r, i)
			g := setup(t, emu, c)
			o := call(t, emu, "GetTime", i32, i32)
			h, m := g.GameTime()
			if int64(h) != o.OutInt(0) || int64(m) != o.OutInt(1) {
				t.Fatalf("%v: Go %d:%d, original %d:%d", c, h, m, o.OutInt(0), o.OutInt(1))
			}
		}
	})

	t.Run("GetDate=Clock.Date", func(t *testing.T) {
		for i := 0; i < n; i++ {
			c := genCase(r, i)
			g := setup(t, emu, c)
			o := call(t, emu, "GetDate", i32, i32, i32)
			y, cyc, d := g.Date()
			if int64(y) != o.OutInt(0) || int64(cyc) != o.OutInt(1) || int64(d) != o.OutInt(2) {
				t.Fatalf("%v: Go (%d,%d,%d), original (%d,%d,%d)", c, y, cyc, d, o.OutInt(0), o.OutInt(1), o.OutInt(2))
			}
		}
	})

	t.Run("GetAmbiente=Clock.AmbientLight", func(t *testing.T) {
		for i := 0; i < n; i++ {
			c := genCase(r, i)
			g := setup(t, emu, c)
			o := call(t, emu, "GetAmbiente", i32, i32)
			b, col := g.AmbientLight()
			if int64(b) != o.OutInt(0) || int64(col) != o.OutInt(1) {
				t.Fatalf("%v: Go (%d,%d), original (%d,%d)", c, b, col, o.OutInt(0), o.OutInt(1))
			}
		}
	})

	t.Run("GetRoundAtTime=Clock.RoundAt", func(t *testing.T) {
		for i := 0; i < n; i++ {
			c := genCase(r, i)
			g := setup(t, emu, c)
			round := randomRound(r)
			if err := emu.WriteGlobalU32("RoundNr", round); err != nil {
				t.Fatal(err)
			}
			g.SetRound(round)
			hour, minute := r.Int32N(24), r.Int32N(60)
			if i%5 == 0 { // argumentos fora da faixa: exercita o overflow int32
				hour, minute = r.Int32N(1<<20)-1<<19, r.Int32N(1<<24)-1<<23
			}
			o := call(t, emu, "GetRoundAtTime", hour, minute)
			if got := g.RoundAt(hour, minute); got != o.EAX {
				t.Fatalf("%v RoundNr=%d RoundAt(%d,%d): Go %d, original %d", c, round, hour, minute, got, o.EAX)
			}
		}
	})

	t.Run("GetRoundForNextMinute=Clock.NextMinuteRound", func(t *testing.T) {
		for i := 0; i < n; i++ {
			c := genCase(r, i)
			g := setup(t, emu, c)
			round := randomRound(r)
			for nextMinuteHangs(round) {
				round = randomRound(r)
			}
			if err := emu.WriteGlobalU32("RoundNr", round); err != nil {
				t.Fatal(err)
			}
			g.SetRound(round)
			o := call(t, emu, "GetRoundForNextMinute")
			if got := g.NextMinuteRound(); got != o.EAX {
				t.Fatalf("%v RoundNr=%#x: Go %#x, original %#x", c, round, got, o.EAX)
			}
		}
	})
}

// nextMinuteHangs marca os RoundNr em que GetRoundForNextMinute entra em
// laço infinito no ORIGINAL (e, por fidelidade, no Go). Mapeado por
// simulação dos laços sem sinal; inalcançável na prática (≈136 anos de
// uptime). Ver o QUIRK em gameclock.Clock.NextMinuteRound.
func nextMinuteHangs(round uint32) bool {
	return round >= 0xFFFFFFA6 && round <= 0xFFFFFFE1
}

// randomRound cobre valores típicos e os extremos de uint32 (overflow).
func randomRound(r *rand.Rand) uint32 {
	switch r.IntN(4) {
	case 0:
		return r.Uint32N(1 << 20)
	case 1:
		return 0xFFFFFFFF - r.Uint32N(200) // perto do overflow
	case 2:
		return r.Uint32N(200)
	default:
		return r.Uint32()
	}
}
