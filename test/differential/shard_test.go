package differential

import (
	"fmt"
	"math/rand/v2"
	"os"
	"sync/atomic"
	"testing"

	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// failFast (TIBIA_FAILFAST no ambiente, o que o runner de mutação põe):
// quando um pedaço falha, os outros param na próxima chamada ao emulador
// (o mutante já foi pego; o resto da rodada é tempo perdido).
var (
	failFast = os.Getenv("TIBIA_FAILFAST") != ""
	abortAll atomic.Bool
)

// stopIfAborted para o teste se outro pedaço já falhou (com failFast).
func stopIfAborted(t testing.TB) {
	if failFast && abortAll.Load() {
		t.Fatalf("parado: outro pedaço falhou")
	}
}

// inShards divide os mundos [0, total) de um teste longo em n pedaços que
// rodam em paralelo, cada um com o próprio emulador e o próprio gerador
// (semente seed1+pedaço, seed2; o pedaço 0 tem a semente de antes). run
// recebe o índice global dos mundos (lo até hi-1), para as regras que
// dependem dele (um modo a cada k mundos). Volta depois que todos acabam e
// diz se todos rodaram (nenhum foi pulado), para as conferências do total.
func inShards(t *testing.T, n, total int, seed1, seed2 uint64,
	run func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int)) bool {
	t.Helper()
	if os.Getenv(emuclient.EnvBinary) == "" {
		t.Skipf("%s não definido: teste diferencial precisa do bin/game original", emuclient.EnvBinary)
	}
	n = max(1, min(n, total))
	var ran atomic.Int32
	t.Run("pedaços", func(t *testing.T) {
		for s := 0; s < n; s++ {
			lo, hi := total*s/n, total*(s+1)/n
			t.Run(fmt.Sprintf("%d_mundos_%d-%d", s, lo, hi-1), func(t *testing.T) {
				t.Parallel()
				defer func() {
					if t.Failed() {
						abortAll.Store(true)
					}
				}()
				emu := emuclient.StartFromEnv(t)
				run(t, emu, rand.New(rand.NewPCG(seed1+uint64(s), seed2)), lo, hi)
				ran.Add(1)
			})
		}
	})
	return int(ran.Load()) == n
}
