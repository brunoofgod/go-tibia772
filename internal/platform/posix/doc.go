// Package posix é o sistema operacional do original (Linux i386 com
// LinuxThreads) emulado sobre a stdlib do Go, sem cgo: os descritores de
// socket, o poll, o modo assíncrono (O_ASYNC com F_SETOWN e o SIGIO), os
// sinais por thread (pendentes, máscara, sigwait, sigpause, kill), o alarm
// e o setitimer.
//
// As portas do código portado têm a forma POSIX (fd int32, errno, sinais
// numerados); este pacote é a implementação única delas, que os adaptadores
// de infrastructure ligam (specs/07-runtime.md, seção 5.2).
//
// Modelo:
//   - Kernel é o processo: a tabela de descritores e as threads.
//   - Thread é uma thread do LinuxThreads (cada uma com o próprio pid): os
//     sinais pendentes e a máscara. Os tratadores são do processo (no
//     LinuxThreads o CLONE_SIGHAND os compartilha).
//   - Um tratador nunca roda no meio do código: o sinal fica pendente e
//     roda no próximo SigPause da thread (o único ponto em que o laço do
//     jogo espera). Isso preserva a ordem observável do original, cujo laço
//     só olha os contadores dos tratadores depois do sigpause.
//   - As esperas (Accept, Read bloqueante, Poll) não são interrompidas por
//     sinal (sem EINTR): as threads que esperam sinais no original os
//     bloqueiam e usam sigwait, e o acceptor acaba pelo close do socket.
//   - fork não existe: Fork devolve 0, como no filho (ADR-008).
package posix

// Os errno do Linux i386 que o código portado testa ou registra.
const (
	EPERM        = 1
	ESRCH        = 3
	EINTR        = 4
	EBADF        = 9
	EAGAIN       = 11
	EINVAL       = 22
	EPIPE        = 32
	ENOTSOCK     = 88
	EADDRINUSE   = 98
	ENOTCONN     = 107
	ETIMEDOUT    = 110
	ECONNREFUSED = 111
	ECONNRESET   = 104
)

// Os sinais do Linux i386.
const (
	SIGHUP  = 1
	SIGINT  = 2
	SIGQUIT = 3
	SIGILL  = 4
	SIGTRAP = 5
	SIGABRT = 6
	SIGBUS  = 7
	SIGFPE  = 8
	SIGKILL = 9
	SIGUSR1 = 10
	SIGSEGV = 11
	SIGUSR2 = 12
	SIGPIPE = 13
	SIGALRM = 14
	SIGTERM = 15
	SIGCHLD = 17
	SIGCONT = 18
	SIGSTOP = 19
	SIGIO   = 29
	NSIG    = 32
)

// Os comandos e flags do fcntl.
const (
	FGetFl    = 3
	FSetFl    = 4
	FSetOwn   = 8
	FGetOwn   = 9
	ONonblock = 0x800
	OAsync    = 0x2000
)
