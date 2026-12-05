package threads

import (
	"runtime"
	"sync"
	"time"
)

// GoPosix é o sistema de verdade: cada thread é uma goroutine, o id é
// sequencial (nunca 0) e o valor do Exit fica para o Join.
type GoPosix struct {
	mu      sync.Mutex
	next    uint32
	threads map[uint32]*goThread
}

type goThread struct {
	done  chan struct{}
	value *int32
}

// exitSignal leva o valor do Exit até o fim da goroutine.
type exitSignal struct{ value *int32 }

var _ Posix = (*GoPosix)(nil)

// Create roda start numa goroutine nova (a pilha é do runtime do Go).
func (p *GoPosix) Create(start func(), _ *Attr) (uint32, int32) {
	p.mu.Lock()
	if p.threads == nil {
		p.threads = map[uint32]*goThread{}
	}
	p.next++
	id := p.next
	th := &goThread{done: make(chan struct{})}
	p.threads[id] = th
	p.mu.Unlock()
	go func() {
		defer close(th.done)
		defer func() {
			if r := recover(); r != nil {
				sig, ok := r.(exitSignal)
				if !ok {
					panic(r)
				}
				th.value = sig.value
			}
		}()
		start()
	}()
	return id, 0
}

// Detach esquece a thread quando ela terminar.
func (p *GoPosix) Detach(id uint32) {
	p.mu.Lock()
	delete(p.threads, id)
	p.mu.Unlock()
}

// Join espera a thread e devolve o valor do Exit.
func (p *GoPosix) Join(id uint32) *int32 {
	p.mu.Lock()
	th := p.threads[id]
	delete(p.threads, id)
	p.mu.Unlock()
	if th == nil {
		return nil
	}
	<-th.done
	return th.value
}

// Exit termina a goroutine que chama com o valor.
func (p *GoPosix) Exit(value *int32) { panic(exitSignal{value}) }

// Usleep dorme os microssegundos.
func (p *GoPosix) Usleep(us int32) { time.Sleep(time.Duration(us) * time.Microsecond) }

// Sleep dorme os segundos.
func (p *GoPosix) Sleep(s int32) { time.Sleep(time.Duration(s) * time.Second) }

// Yield cede a vez.
func (p *GoPosix) Yield() { runtime.Gosched() }
