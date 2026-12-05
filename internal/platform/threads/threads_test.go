package threads

import (
	"sync/atomic"
	"testing"
	"time"
)

// O sistema de verdade: a thread roda, o Join devolve o resultado, a
// desanexada não deixa nada, e o semáforo bloqueia até o Up.
func TestGoPosixStartJoin(t *testing.T) {
	var errs []string
	th := &Threads{Posix: &GoPosix{}, Error: func(s string) { errs = append(errs, s) }}
	id := th.StartThread(func(arg any) int32 { return arg.(int32) * 2 }, int32(21), false)
	if id == 0 {
		t.Fatal("StartThread falhou")
	}
	if got := th.JoinThread(id); got != 42 {
		t.Fatalf("JoinThread = %d, quero 42", got)
	}
	var ran atomic.Bool
	done := make(chan struct{})
	id2 := th.StartThreadStackSize(func(any) int32 { ran.Store(true); close(done); return 7 }, nil, 0x10000, true)
	<-done
	if id2 == 0 || id2 == id {
		t.Fatalf("ids %d %d", id, id2)
	}
	if got := th.JoinThread(id2); got != 0 || !ran.Load() {
		t.Fatalf("desanexada: Join = %d, rodou %v", got, ran.Load())
	}
	if got := th.JoinThread(999); got != 0 {
		t.Fatalf("thread que não existe: %d", got)
	}
	if len(errs) != 0 {
		t.Fatal(errs)
	}
}

func TestSemaphoreBlocks(t *testing.T) {
	s := NewSemaphore(0)
	got := make(chan struct{})
	go func() { s.Down(); close(got) }()
	select {
	case <-got:
		t.Fatal("Down passou sem valor")
	case <-time.After(20 * time.Millisecond):
	}
	s.Up()
	select {
	case <-got:
	case <-time.After(time.Second):
		t.Fatal("Down não acordou com o Up")
	}
	if s.Value() != 0 {
		t.Fatalf("valor %d", s.Value())
	}
}

func TestDelayThread(t *testing.T) {
	th := &Threads{Posix: &GoPosix{}}
	start := time.Now()
	th.DelayThread(0, 0)
	th.DelayThread(0, 2000)
	if time.Since(start) < 2*time.Millisecond {
		t.Fatal("DelayThread(0, 2000) não esperou")
	}
}
