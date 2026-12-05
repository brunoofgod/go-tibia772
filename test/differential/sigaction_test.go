package differential

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/brunoofgod/go-tibia772/internal/platform/sigaction"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// O handler() de mudinc.c: a instalação do tratador com a máscara vazia,
// SA_RESTART (SA_INTERRUPT no SIGALRM) e o tratador antigo devolvido (ou
// SIG_ERR), sobre o sigaction modelado (e registrado) no emulador.

type saSys struct {
	calls []string
	ret   []int
	old   []int
}

func (s *saSys) Sigaction(sig int32, h uintptr, flags uint32) (uintptr, bool) {
	b, _ := json.Marshal(map[string]any{"fn": "sigaction", "sig": sig, "handler": uint32(h), "flags": flags})
	s.calls = append(s.calls, string(b))
	r := s.ret[0]
	s.ret = s.ret[1:]
	if r != 0 {
		return 0, false
	}
	o := s.old[0]
	s.old = s.old[1:]
	return uintptr(uint32(o)), true
}

func TestSigactionHandlerAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	ops := 3000
	if testing.Short() {
		ops = 500
	}
	inShards(t, 1, 1, 14101, 283, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		for i := 0; i < ops; i++ {
			sig := r.Int32N(33)
			h := []uint32{0, 1, 0x804b780, 0x804b900, r.Uint32()}[r.IntN(5)]
			ret, old := []int{0, 0, 0, -1}[r.IntN(4)], []int{0, 1, 0x804b8b0, -1}[r.IntN(4)]
			if err := emu.QMData(map[string]any{"SigactionRet": []int{ret}, "SigactionOld": []int{old}}); err != nil {
				t.Fatal(err)
			}
			sys := &saSys{ret: []int{ret}, old: []int{old}}
			got := uint32(sigaction.Handler(sys, sig, uintptr(h)))
			o := call(t, emu, "_Z7handleriPFviE", sig, h)
			where := fmt.Sprintf("op %d handler(%d, %#x)", i, sig, h)
			var calls []string
			for _, x := range o.Output {
				if x[0] == "call" {
					calls = append(calls, canonJSON(t, []byte(x[1])))
				}
			}
			var goCalls []string
			for _, c := range sys.calls {
				goCalls = append(goCalls, canonJSON(t, []byte(c)))
			}
			if g, e := strings.Join(goCalls, "|"), strings.Join(calls, "|"); g != e {
				t.Fatalf("%s: chamadas Go %s, original %s", where, g, e)
			}
			if got != o.EAX {
				t.Fatalf("%s: retorno Go %#x, original %#x", where, got, o.EAX)
			}
		}
	})
}
