package posix

import (
	"os"
	"sync"
)

// firstFD é o primeiro descritor livre: 0, 1 e 2 são a entrada, a saída e o
// erro padrão.
const firstFD = 3

// Kernel é o processo: a tabela de descritores, as threads e os tratadores
// de sinal.
type Kernel struct {
	mu       sync.Mutex
	files    map[int32]*file
	threads  map[int32]*Thread
	nextPid  int32
	handlers [NSIG]Disposition
	funcs    [NSIG]func(sig int32)
	main     *Thread
}

// Disposition é o destino de um sinal no processo.
type Disposition int

const (
	// Default é o SIG_DFL: o sinal fica pendente para o sigwait e é
	// descartado no SigPause.
	Default Disposition = iota
	// Ignore é o SIG_IGN: o sinal não bloqueado é descartado ao chegar.
	Ignore
	// Handle é um tratador: roda no SigPause da thread.
	Handle
)

// New cria o processo com a thread principal (o pid do processo).
func New() *Kernel {
	k := &Kernel{files: map[int32]*file{}, threads: map[int32]*Thread{}}
	pid := int32(os.Getpid())
	k.main = k.register(pid)
	k.nextPid = pid + 1
	return k
}

// Main é a thread principal.
func (k *Kernel) Main() *Thread { return k.main }

// Getpid é o pid do processo (o da thread principal).
func (k *Kernel) Getpid() int32 { return k.main.pid }

// NewThread registra uma thread nova com um pid próprio, como no
// LinuxThreads. Ela deve chamar Exit no fim.
func (k *Kernel) NewThread() *Thread {
	k.mu.Lock()
	pid := k.nextPid
	for k.threads[pid] != nil {
		pid++
	}
	k.nextPid = pid + 1
	k.mu.Unlock()
	return k.register(pid)
}

func (k *Kernel) register(pid int32) *Thread {
	t := &Thread{k: k, pid: pid}
	t.cond = sync.NewCond(&t.mu)
	k.mu.Lock()
	k.threads[pid] = t
	k.mu.Unlock()
	return t
}

// Thread devolve a thread do pid (nil se não existe).
func (k *Kernel) Thread(pid int32) *Thread {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.threads[pid]
}

// SetDisposition instala o destino de um sinal e devolve o anterior. fn é o
// tratador quando d é Handle.
func (k *Kernel) SetDisposition(sig int32, d Disposition, fn func(sig int32)) (Disposition, bool) {
	if sig <= 0 || sig >= NSIG || sig == SIGKILL || sig == SIGSTOP {
		return Default, false
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	old := k.handlers[sig]
	k.handlers[sig], k.funcs[sig] = d, fn
	if d != Handle {
		k.funcs[sig] = nil
	}
	return old, true
}

func (k *Kernel) disposition(sig int32) (Disposition, func(int32)) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.handlers[sig], k.funcs[sig]
}

// Kill manda o sinal à thread do pid: falso (ESRCH) se ela não existe. O
// sinal 0 só testa a existência.
func (k *Kernel) Kill(pid, sig int32) bool {
	t := k.Thread(pid)
	if t == nil || sig < 0 || sig >= NSIG {
		return false
	}
	if sig != 0 {
		t.Raise(sig)
	}
	return true
}

// allocFD guarda o arquivo no menor descritor livre, como o kernel.
func (k *Kernel) allocFD(f *file) int32 {
	k.mu.Lock()
	defer k.mu.Unlock()
	fd := int32(firstFD)
	for k.files[fd] != nil {
		fd++
	}
	k.files[fd] = f
	f.fd = fd
	return fd
}

func (k *Kernel) file(fd int32) *file {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.files[fd]
}
