package posix

import (
	"sync"
	"time"
)

// Thread é uma thread do LinuxThreads: o pid, os sinais pendentes, a
// máscara e os temporizadores (alarm e setitimer).
type Thread struct {
	k       *Kernel
	pid     int32
	mu      sync.Mutex
	cond    *sync.Cond
	pending uint32 // bit n: o sinal n pendente
	mask    uint32 // bit n: o sinal n bloqueado
	alarm   *time.Timer
	alarmAt time.Time
	itimer  *time.Ticker
	stop    chan struct{}
}

func bit(sig int32) uint32 { return 1 << uint(sig) }

// Pid é o pid da thread.
func (t *Thread) Pid() int32 { return t.pid }

// Raise torna o sinal pendente na thread. O sinal ignorado e não bloqueado
// é descartado, como no Linux (que só guarda o ignorado se estiver
// bloqueado).
func (t *Thread) Raise(sig int32) {
	if sig <= 0 || sig >= NSIG {
		return
	}
	d, _ := t.k.disposition(sig)
	t.mu.Lock()
	defer t.mu.Unlock()
	if d == Ignore && t.mask&bit(sig) == 0 {
		return
	}
	t.pending |= bit(sig)
	t.cond.Broadcast()
}

// Pending são os sinais pendentes (bit n: o sinal n).
func (t *Thread) Pending() uint32 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.pending
}

// Block é o sigblock: junta mask aos bloqueados e devolve a máscara antiga.
func (t *Thread) Block(mask uint32) uint32 {
	t.mu.Lock()
	defer t.mu.Unlock()
	old := t.mask
	t.mask |= mask
	return old
}

// SetMask é o sigsetmask: troca a máscara e devolve a antiga.
func (t *Thread) SetMask(mask uint32) uint32 {
	t.mu.Lock()
	defer t.mu.Unlock()
	old := t.mask
	t.mask = mask
	return old
}

// BlockAll é o sigfillset e o sigprocmask(SIG_SETMASK) das threads das
// conexões.
func (t *Thread) BlockAll() { t.SetMask(^uint32(0)) }

// Sigwait espera um sinal pendente qualquer, tira-o e o devolve; com vários,
// o de menor número primeiro (a ordem do Linux para os sinais padrão).
func (t *Thread) Sigwait() int32 {
	t.mu.Lock()
	defer t.mu.Unlock()
	for t.pending == 0 {
		t.cond.Wait()
	}
	return t.take()
}

// SigwaitTimeout é o Sigwait com prazo: 0 se nada chegou.
func (t *Thread) SigwaitTimeout(d time.Duration) int32 {
	timer := time.AfterFunc(d, func() {
		t.mu.Lock()
		t.cond.Broadcast()
		t.mu.Unlock()
	})
	defer timer.Stop()
	deadline := time.Now().Add(d)
	t.mu.Lock()
	defer t.mu.Unlock()
	for t.pending == 0 {
		if !time.Now().Before(deadline) {
			return 0
		}
		t.cond.Wait()
	}
	return t.take()
}

// take tira o pendente de menor número (com t.mu).
func (t *Thread) take() int32 {
	for sig := int32(1); sig < NSIG; sig++ {
		if t.pending&bit(sig) != 0 {
			t.pending &^= bit(sig)
			return sig
		}
	}
	return 0
}

// SigPause é o sigpause(0): desbloqueia tudo, espera e entrega os sinais
// pendentes em ordem (os tratadores rodam aqui, na própria thread) e volta
// quando ao menos um tratador rodou, com a máscara antiga. Os sinais
// ignorados ou sem tratador são descartados sem acordar (o SIG_DFL que
// terminaria o processo não termina: o código portado instala tratadores
// para todos os sinais que recebe).
func (t *Thread) SigPause() {
	t.mu.Lock()
	old := t.mask
	t.mask = 0
	for {
		for t.pending == 0 {
			t.cond.Wait()
		}
		var run []int32
		for t.pending != 0 {
			run = append(run, t.take())
		}
		t.mu.Unlock()
		handled := false
		for _, sig := range run {
			if d, fn := t.k.disposition(sig); d == Handle && fn != nil {
				fn(sig)
				handled = true
			}
		}
		t.mu.Lock()
		if handled {
			t.mask = old
			t.mu.Unlock()
			return
		}
	}
}

// Alarm é o alarm(s): o SIGALRM para esta thread daqui a s segundos (0
// desarma) e devolve os segundos que faltavam do anterior (arredondados
// para cima, como o Linux).
func (t *Thread) Alarm(s int32) int32 {
	t.mu.Lock()
	defer t.mu.Unlock()
	left := int32(0)
	if t.alarm != nil && t.alarm.Stop() {
		rem := time.Until(t.alarmAt)
		left = int32((rem + time.Second - 1) / time.Second)
		if left < 1 {
			left = 1
		}
	}
	t.alarm = nil
	if s > 0 {
		d := time.Duration(s) * time.Second
		t.alarmAt = time.Now().Add(d)
		t.alarm = time.AfterFunc(d, func() { t.Raise(SIGALRM) })
	}
	return left
}

// SetTimer é o setitimer(ITIMER_REAL) com o intervalo igual ao valor: o
// SIGALRM a cada usec microssegundos (0 desarma).
func (t *Thread) SetTimer(usec int32) {
	t.mu.Lock()
	if t.itimer != nil {
		t.itimer.Stop()
		close(t.stop)
		t.itimer, t.stop = nil, nil
	}
	if usec <= 0 {
		t.mu.Unlock()
		return
	}
	tk := time.NewTicker(time.Duration(usec) * time.Microsecond)
	stop := make(chan struct{})
	t.itimer, t.stop = tk, stop
	t.mu.Unlock()
	go func() {
		for {
			select {
			case <-tk.C:
				t.Raise(SIGALRM)
			case <-stop:
				return
			}
		}
	}()
}

// Exit desarma os temporizadores e tira a thread do processo (o pid deixa
// de receber sinais).
func (t *Thread) Exit() {
	t.Alarm(0)
	t.SetTimer(0)
	t.k.mu.Lock()
	if t.k.threads[t.pid] == t {
		delete(t.k.threads, t.pid)
	}
	t.k.mu.Unlock()
}
