package tcpserver

import (
	"time"

	"github.com/brunoofgod/go-tibia772/internal/network/domain/communication"
	"github.com/brunoofgod/go-tibia772/internal/platform/posix"
)

// Threads são as threads do processo com os pids do LinuxThreads: o
// composition root dá as do jogo, para que a thread de um cliente tenha o
// mesmo pid no pool dos personagens e nos sinais.
type Threads interface {
	// Start roda fn numa thread nova e devolve o id (0: falhou).
	Start(fn func()) uint32
	// Join espera a thread do id acabar.
	Join(id uint32)
	// Current é a thread de quem chama.
	Current() *posix.Thread
}

// OS são as chamadas do sistema das threads da comunicação
// (communication.OS e communication.Socket) sobre o posix: os descritores
// do processo e os sinais e o alarm da thread que chama.
type OS struct {
	K       *posix.Kernel
	Threads Threads
}

var (
	_ communication.OS     = OS{}
	_ communication.Socket = OS{}
)

func (o OS) thread() *posix.Thread {
	if t := o.Threads.Current(); t != nil {
		return t
	}
	return o.K.Main()
}

// communication.Socket

func (o OS) Read(fd int32, p []byte) (n, errno int32)  { return o.K.Read(fd, p) }         // origin: read (libc)
func (o OS) Write(fd int32, p []byte) (n, errno int32) { return o.thread().Write(fd, p) } // origin: write (libc), com o SIGPIPE

// Poll é o poll(POLLIN) sem espera: o retorno e se há o que ler.
func (o OS) Poll(fd int32) (ret int32, readable bool) { // origin: poll (libc)
	r := o.K.Poll(fd, 0)
	return r, r > 0
}
func (o OS) Usleep(us int32) { time.Sleep(time.Duration(us) * time.Microsecond) } // origin: usleep (libc)
func (o OS) Alarm(s int32)   { o.thread().Alarm(s) }                              // origin: alarm (libc)

// communication.OS

func (o OS) Fcntl(fd, cmd, arg int32) int32 { return o.K.Fcntl(fd, cmd, arg) } // origin: fcntl (libc)

// BlockSignals é o sigfillset com o sigprocmask(SIG_SETMASK): os sinais da
// thread só saem pelo sigwait.
func (o OS) BlockSignals()                     { o.thread().BlockAll() }
func (o OS) Sigwait() int32                    { return o.thread().Sigwait() }                // origin: sigwait (libc)
func (o OS) Close(fd int32) (ret, errno int32) { return o.K.Close(fd) }                       // origin: close (libc)
func (o OS) Sleep(s int32)                     { time.Sleep(time.Duration(s) * time.Second) } // origin: sleep (libc)
func (o OS) OpenTCP() int32                    { return o.K.OpenTCP() }                       // origin: socket (libc)
func (o OS) SetLinger(fd int32) int32          { return o.K.SetLinger(fd) }                   // origin: setsockopt(SO_LINGER) (libc)
func (o OS) SetReuse(fd int32, addr string, port int32) (ret, errno int32) { // origin: setsockopt(SO_REUSEADDR) (libc)
	return o.K.SetReuse(fd, addr, port)
}
func (o OS) Bind(fd int32, addr string, port int32) (ret, errno int32) { // origin: bind (libc)
	return o.K.Bind(fd, addr, port)
}
func (o OS) Listen(fd, backlog int32) (ret, errno int32) { return o.K.Listen(fd, backlog) } // origin: listen (libc)
func (o OS) Accept(fd int32) (conn, errno int32)         { return o.K.Accept(fd) }          // origin: accept (libc)
