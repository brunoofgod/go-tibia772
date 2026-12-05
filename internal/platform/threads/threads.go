// Package threads são as threads e os semáforos do servidor (threads.c):
// uma camada fina sobre as threads do sistema. O sistema é a interface
// Posix; a de verdade usa goroutines.
package threads

import (
	"fmt"
	"sync"
)

// Posix é o que threads.c pede ao sistema (o pthread, o sleep e o
// sched_yield). Create devolve o id da thread e o código de erro (0: ok).
type Posix interface {
	Create(start func(), attr *Attr) (id uint32, errno int32)
	Detach(id uint32)
	// Join espera a thread e devolve o valor do pthread_exit (nil: nenhum).
	Join(id uint32) *int32
	// Exit termina a thread que chama com o valor (não volta).
	Exit(value *int32)
	Usleep(us int32)
	Sleep(s int32)
	Yield()
}

// Attr são os atributos da thread: o tamanho da pilha e, se dada, a pilha.
type Attr struct {
	StackSize uint32
	Stack     uintptr
}

// Threads são as funções de threads.c sobre o sistema.
type Threads struct {
	Posix Posix
	Error func(text string)
}

func (t *Threads) errorf(format string, args ...any) { t.Error(fmt.Sprintf(format, args...)) }

// Func é o corpo da thread: o argumento e o resultado.
type Func func(arg any) int32

// ThreadStarter roda o corpo e termina a thread: com o resultado (que
// JoinThread devolve) ou, desanexada, sem nada.
//
// origin: ThreadStarter @0x08068540 (threads.c)
func (t *Threads) ThreadStarter(fn Func, arg any, detach bool) {
	if detach {
		fn(arg)
		t.Posix.Exit(nil)
		return
	}
	v := fn(arg)
	t.Posix.Exit(&v)
}

func (t *Threads) start(fn Func, arg any, attr *Attr, detach bool) uint32 {
	id, errno := t.Posix.Create(func() { t.ThreadStarter(fn, arg, detach) }, attr)
	if errno != 0 {
		t.errorf("StartThread: Kann Thread nicht anlegen; Fehlercode %d.\n", errno)
		return 0
	}
	if detach {
		t.Posix.Detach(id)
	}
	return id
}

// StartThread liga a thread (0: a falha, com o erro).
//
// origin: StartThread(int (*)(void*), void*, bool) @0x080685a0 (threads.c)
func (t *Threads) StartThread(fn Func, arg any, detach bool) uint32 {
	return t.start(fn, arg, nil, detach)
}

// StartThreadStackSize liga a thread com o tamanho da pilha.
//
// origin: StartThread(int (*)(void*), void*, unsigned int, bool) @0x08068630 (threads.c)
func (t *Threads) StartThreadStackSize(fn Func, arg any, stackSize uint32, detach bool) uint32 {
	return t.start(fn, arg, &Attr{StackSize: stackSize}, detach)
}

// StartThreadStack liga a thread na pilha dada.
//
// origin: StartThread(int (*)(void*), void*, void*, unsigned int, bool) @0x080686e0 (threads.c)
func (t *Threads) StartThreadStack(fn Func, arg any, stack uintptr, stackSize uint32, detach bool) uint32 {
	return t.start(fn, arg, &Attr{StackSize: stackSize, Stack: stack}, detach)
}

// DelayThread espera: os segundos e os microssegundos (com os dois em 0,
// só cede a vez; só segundos, o sleep).
//
// origin: DelayThread @0x08068790 (threads.c)
func (t *Threads) DelayThread(seconds, useconds int32) {
	switch {
	case useconds != 0:
		t.Posix.Usleep(seconds*1000000 + useconds)
	case seconds != 0:
		t.Posix.Sleep(seconds)
	default:
		t.Posix.Yield()
	}
}

// JoinThread espera a thread e devolve o resultado dela (0 sem).
//
// origin: JoinThread @0x080687d0 (threads.c)
func (t *Threads) JoinThread(id uint32) int32 {
	if v := t.Posix.Join(id); v != nil {
		return *v
	}
	return 0
}

// Semaphore é o semáforo contador: Down espera um valor positivo e o
// diminui; Up o aumenta e acorda quem espera.
//
// origin: Semaphore (threads.c)
type Semaphore struct {
	value int32
	mu    sync.Mutex
	cond  sync.Cond
}

// NewSemaphore cria o semáforo com o valor inicial.
//
// origin: Semaphore::Semaphore @0x08068810 (threads.c)
func NewSemaphore(value int32) *Semaphore {
	s := &Semaphore{value: value}
	s.cond.L = &s.mu
	return s
}

// Down espera o valor positivo e o diminui.
//
// origin: Semaphore::down @0x08068970 (threads.c)
func (s *Semaphore) Down() {
	s.mu.Lock()
	for s.value <= 0 {
		s.cond.Wait()
	}
	s.value--
	s.mu.Unlock()
}

// Up aumenta o valor e acorda um que espera.
//
// origin: Semaphore::up @0x080689e0 (threads.c)
func (s *Semaphore) Up() {
	s.mu.Lock()
	s.value++
	s.mu.Unlock()
	s.cond.Signal()
}

// Value é o valor atual.
func (s *Semaphore) Value() int32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.value
}
