package differential

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/platform/threads"
	"github.com/brunoofgod/go-tibia772/tools/emu/emuclient"
)

// As threads e os semáforos (threads.c): StartThread nas três formas,
// ThreadStarter, DelayThread, JoinThread e o Semaphore, com o pthread, o
// usleep, o sleep e o sched_yield modelados (e registrados) no emulador.
// O corpo da thread é GetGameThreadPID, um stub que devolve um número; a
// espera do semáforo sem valor é outra thread subindo-o (o modelo do
// pthread_cond_wait). O teste compara as chamadas, os erros, os retornos,
// a saída da thread e o valor do semáforo.

const (
	thStarter = 0x8068540 // ThreadStarter
	thBody    = 0x8056800 // GetGameThreadPID: o corpo das threads do teste
	thSemSize = 0x4c
)

type thrWorld struct {
	t     *testing.T
	emu   *emuclient.Client
	th    *threads.Threads
	errs  []string
	calls []string
	seq   map[string][]any
	cur   [3]uint32 // o corpo, o argumento e o detach da thread que está sendo criada
	gp    int32
}

func (w *thrWorld) rec(m map[string]any) {
	b, _ := json.Marshal(m)
	w.calls = append(w.calls, canonJSON(w.t, b))
}

func (w *thrWorld) pop(key string, def any) any {
	s := w.seq[key]
	if len(s) == 0 {
		return def
	}
	w.seq[key] = s[1:]
	return s[0]
}

// thrPosix é o pthread do lado Go, igual aos modelos do emulador.
type thrPosix struct{ w *thrWorld }

func (p thrPosix) Create(_ func(), attr *threads.Attr) (uint32, int32) {
	w := p.w
	if attr != nil {
		w.rec(map[string]any{"fn": "pthread_attr_init"})
		if attr.Stack != 0 {
			w.rec(map[string]any{"fn": "pthread_attr_setstack", "stack": uint32(attr.Stack), "size": attr.StackSize})
		} else {
			w.rec(map[string]any{"fn": "pthread_attr_setstacksize", "size": attr.StackSize})
		}
	}
	w.rec(map[string]any{"fn": "pthread_create", "attr": b01(attr != nil), "start": thStarter, "body": w.cur[0], "arg": w.cur[1], "detach": w.cur[2]})
	ret := int32(w.pop("PthreadCreateRet", 0).(int))
	id := uint32(0xdead) // sem a thread, o id fica indefinido
	if ret == 0 {
		id = uint32(w.pop("PthreadId", 0x9009).(int))
	}
	if attr != nil {
		w.rec(map[string]any{"fn": "pthread_attr_destroy"})
	}
	return id, ret
}

func (p thrPosix) Detach(id uint32) { p.w.rec(map[string]any{"fn": "pthread_detach", "id": id}) }

func (p thrPosix) Join(id uint32) *int32 {
	p.w.rec(map[string]any{"fn": "pthread_join", "id": id})
	v := p.w.pop("PthreadJoinValue", nil)
	if v == nil {
		return nil
	}
	x := int32(v.(int))
	return &x
}

func (p thrPosix) Exit(v *int32) {
	var value any
	if v != nil {
		value = *v
	}
	p.w.rec(map[string]any{"fn": "pthread_exit", "value": value})
}

func (p thrPosix) Usleep(us int32) { p.w.rec(map[string]any{"fn": "usleep", "us": uint32(us)}) }
func (p thrPosix) Sleep(s int32)   { p.w.rec(map[string]any{"fn": "sleep", "s": uint32(s)}) }
func (p thrPosix) Yield()          { p.w.rec(map[string]any{"fn": "sched_yield"}) }

func (w *thrWorld) step(r *rand.Rand, semp **threads.Semaphore, semAddr uint32, where string) {
	sem := *semp
	t := w.t
	w.gp = r.Int32N(5000)
	w.seq = map[string][]any{
		"PthreadCreateRet": {[]int{0, 0, 0, 11, 12}[r.IntN(5)]},
		"PthreadId":        {[]int{0x9009, 0x400, 77}[r.IntN(3)]},
	}
	if r.IntN(3) != 0 {
		w.seq["PthreadJoinValue"] = []any{r.IntN(2000) - 1000}
	}
	qd := map[string]any{"ThreadsRecord": 1, "GameThreadPID": w.gp}
	for k, v := range w.seq {
		qd[k] = append([]any(nil), v...)
	}
	if err := w.emu.QMData(qd); err != nil {
		t.Fatal(err)
	}
	arg, detach := r.Uint32(), r.IntN(2) == 0
	body := threads.Func(func(any) int32 { return w.gp })
	w.cur = [3]uint32{thBody, arg, uint32(b01(detach))}
	var o emuclient.Result
	var goRet any
	emuRet := func() any { return o.EAX }
	exit := false
	switch k := r.IntN(10); k {
	case 0:
		where += " StartThread"
		goRet = w.th.StartThread(body, arg, detach)
		o = call(t, w.emu, "_Z11StartThreadPFiPvES_b", uint32(thBody), arg, b01(detach))
	case 1:
		size := []uint32{0x10000, 0x4000, 0}[r.IntN(3)]
		where += " StartThread(pilha)"
		goRet = w.th.StartThreadStackSize(body, arg, size, detach)
		o = call(t, w.emu, "_Z11StartThreadPFiPvES_jb", uint32(thBody), arg, size, b01(detach))
	case 2:
		stack, size := uint32(0x40000000+r.IntN(1000)*16), []uint32{0x10000, 0x4000}[r.IntN(2)]
		where += " StartThread(pilha dada)"
		goRet = w.th.StartThreadStack(body, arg, uintptr(stack), size, detach)
		o = call(t, w.emu, "_Z11StartThreadPFiPvES_S_jb", uint32(thBody), arg, stack, size, b01(detach))
	case 3:
		id := r.Uint32()
		where += " JoinThread"
		goRet = uint32(w.th.JoinThread(id))
		o = call(t, w.emu, "_Z10JoinThreadm", id)
	case 4:
		s, us := []int32{0, 0, 1, 5}[r.IntN(4)], []int32{0, 0, 100, 999999}[r.IntN(4)]
		where += fmt.Sprintf(" DelayThread(%d, %d)", s, us)
		w.th.DelayThread(s, us)
		o = call(t, w.emu, "_Z11DelayThreadii", s, us)
		goRet, emuRet = nil, func() any { return nil }
	case 5:
		where += " ThreadStarter"
		blk, err := w.emu.Alloc(16, w3le(uint32(thBody), arg, uint32(b01(detach))))
		if err != nil {
			t.Fatal(err)
		}
		w.th.ThreadStarter(body, arg, detach)
		o = call(t, w.emu, "_Z13ThreadStarterPv", blk)
		goRet, emuRet, exit = nil, func() any { return nil }, true
	default:
		where += " Semaphore"
		if k == 6 && r.IntN(4) == 0 { // um semáforo novo
			v := r.Int32N(6) - 2
			sem = threads.NewSemaphore(v)
			*semp = sem
			o = call(t, w.emu, "_ZN9SemaphoreC1Ei", semAddr, v)
		} else if r.IntN(2) == 0 {
			where += ".down"
			start := sem.Value() // antes da goroutine, que pode descer logo
			done := make(chan struct{})
			go func(s *threads.Semaphore) { s.Down(); close(done) }(sem)
			for v := start; v <= 0; v++ { // espera; outra thread sobe o semáforo
				select {
				case <-done:
					t.Fatalf("%s: Down não esperou o valor %d", where, v)
				case <-time.After(time.Millisecond):
				}
				w.rec(map[string]any{"fn": "pthread_cond_wait"})
				sem.Up()
			}
			<-done
			o = call(t, w.emu, "_ZN9Semaphore4downEv", semAddr)
		} else {
			where += ".up"
			sem.Up()
			o = call(t, w.emu, "_ZN9Semaphore2upEv", semAddr)
		}
		goRet, emuRet = nil, func() any { return nil }
		b, err := w.emu.Read(semAddr, 4)
		if err != nil {
			t.Fatal(err)
		}
		if g, e := sem.Value(), int32(binary.LittleEndian.Uint32(b)); g != e {
			t.Fatalf("%s: valor Go %d, original %d", where, g, e)
		}
	}
	if o.Thrown != nil || (o.Exit != nil) != exit {
		t.Fatalf("%s: o original lançou %v / saiu %v", where, o.Thrown, o.Exit)
	}
	var calls []string
	for _, x := range o.Output {
		if x[0] == "call" {
			calls = append(calls, canonJSON(t, []byte(x[1])))
		}
	}
	if g, e := strings.Join(w.calls, "\n"), strings.Join(calls, "\n"); g != e {
		t.Fatalf("%s: chamadas\nGo:\n%s\noriginal:\n%s", where, g, e)
	}
	w.calls = nil
	if strings.Join(o.Errors(), "") != strings.Join(w.errs, "") {
		t.Fatalf("%s: erros Go %q, original %q", where, w.errs, o.Errors())
	}
	w.errs = nil
	if g, e := fmt.Sprint(goRet), fmt.Sprint(emuRet()); g != e {
		t.Fatalf("%s: retorno Go %s, original %s", where, g, e)
	}
}

func TestThreadsAgainstOriginal(t *testing.T) {
	t.Parallel() // cada teste tem o próprio emulador
	worlds, ops := 4, 1500
	if testing.Short() {
		worlds, ops = 2, 300
	}
	inShards(t, 2, worlds, 13601, 283, func(t *testing.T, emu *emuclient.Client, r *rand.Rand, lo, hi int) {
		if err := emu.Stub("_Z16GetGameThreadPIDv"); err != nil {
			t.Fatal(err)
		}
		for k := lo; k < hi; k++ {
			w := &thrWorld{t: t, emu: emu}
			w.th = &threads.Threads{Posix: thrPosix{w}, Error: func(s string) { w.errs = append(w.errs, s) }}
			semAddr, err := emu.Alloc(thSemSize, nil)
			if err != nil {
				t.Fatal(err)
			}
			call(t, emu, "_ZN9SemaphoreC1Ei", semAddr, int32(1))
			sem := threads.NewSemaphore(1)
			for i := 0; i < ops; i++ {
				w.step(r, &sem, semAddr, fmt.Sprintf("mundo %d op %d", k, i))
			}
		}
	})
}
