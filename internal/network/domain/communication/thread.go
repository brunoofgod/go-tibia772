package communication

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/network/domain/connection"
)

// As threads da comunicação (communication.c, fatia 4): a thread de cada
// cliente (a máquina dos sinais), a thread que aceita as conexões, o socket
// do servidor, o início e o fim. No Go as threads são goroutines e os
// sinais são eventos; as pilhas próprias do original (UseOwnStacks) não
// existem.

const (
	sigHUP       = 1
	sigPIPE      = 13
	sigUSR2      = 12
	sigALRM      = 14
	sigIO        = 29
	fSetOwn      = 8
	fSetFl       = 4
	oAsyncNonblk = 0x2800 // O_NONBLOCK | O_ASYNC
	loginTimeout = 5      // segundos para o pacote do login
	listenQueue  = 0x200
	threadStack  = 0x10000
	printInfo    = 1
	printWarn    = 2
)

// OS são as chamadas do sistema operacional das threads e do socket do
// servidor; as que falham devolvem o errno.
type OS interface {
	Fcntl(fd, cmd, arg int32) int32
	BlockSignals()  // sigfillset e sigprocmask(SIG_SETMASK)
	Sigwait() int32 // o próximo sinal (evento) da thread
	Close(fd int32) (ret, errno int32)
	Sleep(s int32)
	OpenTCP() int32 // socket(AF_INET, SOCK_STREAM, 0)
	SetLinger(fd int32) int32
	// SetReuse é o setsockopt(SO_REUSEADDR) com o endereço como valor (o
	// quirk do original)
	SetReuse(fd int32, addr string, port int32) (ret, errno int32)
	Bind(fd int32, addr string, port int32) (ret, errno int32)
	Listen(fd, backlog int32) (ret, errno int32)
	Accept(fd int32) (conn, errno int32)
}

// ThreadEnv é o lado de fora das threads.
type ThreadEnv interface {
	IOEnv
	// StartConnection é o StartThread(HandleConnection, fd, 64 KiB, true)
	StartConnection(fd int32) bool
	// StartAcceptor é o StartThread(AcceptorThreadLoop, 0, false) (0: falhou)
	StartAcceptor() uint32
	JoinThread(id uint32)
	FileExists(path string) bool
	InitQueryManagerPool()
	ExitQueryManagerPool()
	// InitPrivateKey é o TRSAPrivateKey::init com os primos da configuração
	InitPrivateKey()
}

// Threads é o estado das threads da comunicação.
//
// origin: TCPSocket, AcceptorThread, AcceptorThreadPID, UseOwnStacks
type Threads struct {
	TCPSocket         int32
	AcceptorThread    uint32
	AcceptorThreadPID int32
	UseOwnStacks      bool
	BindAddress       string // a configuração
	GamePort          int32
}

// closeWith fecha o socket com o erro numerado do original ("(1)" a "(4)").
func closeWith(fd int32, fn string, n int, env ThreadEnv, osys OS) {
	if r, errno := osys.Close(fd); r < 0 {
		ioErrorf(env, "%s: Fehler %d beim Schlie\xdfen der Socket (%d).\n", fn, errno, n)
	}
}

// CommunicationThread é a thread de um cliente: pega uma conexão livre,
// prepara o socket (o dono, o modo assíncrono, os sinais, o prazo do
// login) e lê o primeiro comando; depois atende os sinais enquanto o jogo
// roda e a conexão está boa: SIGHUP e SIGPIPE fecham; SIGUSR1 (o jogo
// terminou o comando) e SIGIO (chegaram dados) leem o próximo comando, ou
// marcam a espera se o jogo ainda não terminou; SIGUSR2 manda o anel;
// SIGALRM no login é o prazo vencido. No fim espera o jogo soltar a
// conexão, fecha o socket e a libera.
//
// origin: CommunicationThread @0x080de280 (communication.c)
func (cm *Comm) CommunicationThread(fd int32, conns *connection.Table, env ThreadEnv, sock Socket, osys OS) {
	const fn = "CommunicationThread"
	c := conns.AssignFreeConnection(env)
	if c == nil {
		env.Print(printWarn, "Keine Verbindung mehr frei.\n")
		closeWith(fd, fn, 1, env, osys)
		return
	}
	c.Connect(fd, env)
	c.DataPending = false
	if osys.Fcntl(fd, fSetOwn, env.GetPID()) < 0 {
		ioErrorf(env, "CommunicationThread: F_SETOWN fehlgeschlagen f\xfcr Socket %d.\n", fd)
		closeWith(fd, fn, 2, env, osys)
		c.Free()
		return
	}
	if osys.Fcntl(fd, fSetFl, oAsyncNonblk) < 0 {
		ioErrorf(env, "ConnectionThread: F_SETFL fehlgeschlagen f\xfcr Socket %d.\n", fd)
		closeWith(fd, fn, 3, env, osys)
		c.Free()
		return
	}
	osys.BlockSignals()
	sock.Alarm(loginTimeout)
	if !cm.ReceiveCommand(c, env, sock) {
		c.Close(true, env)
	}
	c.WaitingForACK = false
	for env.GameRunning() && c.ConnectionIsOk {
		switch osys.Sigwait() {
		case sigHUP, sigPIPE:
			c.Close(false, env)
		case sigUSR1:
			if !c.WaitingForACK {
				continue
			}
			cm.nextCommand(c, env, sock)
		case sigIO:
			cm.nextCommand(c, env, sock)
		case sigUSR2:
			if !cm.SendData(c, env, sock) {
				c.Close(false, env)
			}
		case sigALRM:
			if c.State == connection.StateConnected {
				env.Print(printWarn, fmt.Sprintf("Login-TimeOut f\xfcr Socket %d.\n", fd))
				c.Close(false, env)
			}
		}
	}
	for c.State >= connection.StateLogin && c.State <= connection.StateLogout {
		env.DelayThread(1, 0)
	}
	if c.ClosingIsDelayed {
		env.DelayThread(2, 0)
	}
	closeWith(fd, fn, 4, env, osys)
	c.Free()
}

// nextCommand: o jogo ainda não terminou o comando anterior (espera o
// SIGUSR1) ou o próximo é lido (o erro fecha a conexão).
func (cm *Comm) nextCommand(c *connection.Conn, env ThreadEnv, sock Socket) {
	if c.DataPending {
		c.WaitingForACK = true
		return
	}
	c.WaitingForACK = false
	if !cm.ReceiveCommand(c, env, sock) {
		c.Close(true, env)
	}
}

// HandleConnection é a thread nova: a do cliente e a conta das conexões
// ativas. (O original desconta a pilha própria e captura as exceções que
// escapam: no Go não há nenhuma das duas.)
//
// origin: HandleConnection @0x080de550 (communication.c)
func (cm *Comm) HandleConnection(fd int32, conns *connection.Table, env ThreadEnv, sock Socket, osys OS) {
	cm.CommunicationThread(fd, conns, env, sock, osys)
	cm.DecrementActiveConnections()
}

// OpenSocket abre o socket do servidor: sem LINGER, o SO_REUSEADDR, o bind
// (que, falhando, insiste a cada segundo) e o listen.
// QUIRK: o SO_REUSEADDR recebe o endereço (16 bytes) como valor; as
// falhas do LINGER e do SO_REUSEADDR deixam o socket aberto em TCPSocket.
//
// origin: OpenSocket @0x080de690 (communication.c)
func (t *Threads) OpenSocket(env ThreadEnv, osys OS) bool {
	env.Print(printInfo, "Starte Game-Server...\n")
	env.Print(printInfo, fmt.Sprintf("Pid %d - horche an Port %d\n", env.GetPID(), t.GamePort))
	t.TCPSocket = osys.OpenTCP()
	if t.TCPSocket < 0 {
		ioErrorf(env, "LaunchServer: Kann Socket nicht \xf6ffnen.\n")
		return false
	}
	if osys.SetLinger(t.TCPSocket) < 0 {
		ioErrorf(env, "LaunchServer: Socket wurde nicht auf LINGER=0 gesetzt.\n")
		return false
	}
	if r, errno := osys.SetReuse(t.TCPSocket, t.BindAddress, t.GamePort); r != 0 {
		ioErrorf(env, "LaunchServer: Fehler %d bei setsockopt.\n", errno)
		return false
	}
	if r, errno := osys.Bind(t.TCPSocket, t.BindAddress, t.GamePort); r < 0 {
		ioErrorf(env, "LaunchServer: Fehler %d bei bind.\n", errno)
		env.Print(printInfo, "Bind Error Again -> Begin FloodBind :(\n")
		for {
			if r, _ := osys.Bind(t.TCPSocket, t.BindAddress, t.GamePort); r >= 0 {
				break
			}
			osys.Sleep(1)
		}
	}
	if r, errno := osys.Listen(t.TCPSocket, listenQueue); r < 0 {
		ioErrorf(env, "LaunchServer: Fehler %d bei listen.\n", errno)
		return false
	}
	return true
}

// AcceptorThreadLoop aceita os clientes enquanto o jogo roda: cada um ganha
// uma thread (HandleConnection), até 1.100; no fim espera as threads
// acabarem.
//
// origin: AcceptorThreadLoop @0x080de8b0 (communication.c)
func (cm *Comm) AcceptorThreadLoop(t *Threads, env ThreadEnv, osys OS) {
	const fn = "AcceptorThreadLoop"
	t.AcceptorThreadPID = env.GetPID()
	env.Print(printInfo, "Warte auf Clients...\n")
	for env.GameRunning() {
		fd, errno := osys.Accept(t.TCPSocket)
		if fd < 0 {
			if env.GameRunning() {
				ioErrorf(env, "AcceptorThreadLoop: Fehler %d beim Accept.\n", errno)
			}
			continue
		}
		if cm.ActiveConnections > connection.MaxConnections-1 {
			env.Print(printWaitLevel, "Keine Verbindung mehr frei.\n")
			closeWith(fd, fn, 3, env, osys)
			continue
		}
		cm.IncrementActiveConnections()
		if !env.StartConnection(fd) {
			env.Print(printWaitLevel, "Kann neuen Thread nicht anlegen.\n")
			closeWith(fd, fn, 4, env, osys)
			cm.DecrementActiveConnections()
		}
	}
	t.AcceptorThreadPID = 0
	if cm.ActiveConnections > 0 {
		env.Print(printWaitLevel, fmt.Sprintf("Warte auf Beendigung von %d Communication-Threads...\n", cm.ActiveConnections))
		for cm.ActiveConnections > 0 {
			osys.Sleep(1)
		}
	}
}

// InitCommunication: as pilhas (o print diz qual o original usaria), o
// pool do QueryManager, o socket do servidor, o histórico da carga, a fila
// vazia, a chave RSA e a thread que aceita os clientes. Sem o socket ou
// sem a thread, o erro.
//
// origin: InitCommunication @0x080dec60 (communication.c)
func (cm *Comm) InitCommunication(t *Threads, env ThreadEnv, osys OS) error {
	t.UseOwnStacks = !env.FileExists("/etc/image-release")
	if t.UseOwnStacks {
		env.Print(printWarn, "Verwende eigene Stacks.\n")
	} else {
		env.Print(printWarn, "Verwende verkleinerte Bibliotheks-Stacks.\n")
	}
	env.InitQueryManagerPool()
	cm.ActiveConnections, t.TCPSocket = 0, -1
	t.OpenSocket(env, osys)
	if t.TCPSocket == -1 {
		return fmt.Errorf("cannot open socket")
	}
	cm.InitLoadHistory(env)
	cm.Waitinglist.Head = nil
	env.InitPrivateKey()
	if t.AcceptorThread = env.StartAcceptor(); t.AcceptorThread == 0 {
		return fmt.Errorf("cannot start acceptor thread")
	}
	return nil
}

// ExitCommunication derruba as conexões (SIGHUP a cada thread e uma
// rodada de ProcessConnections), fecha o socket do servidor, acorda e
// espera a thread que aceita os clientes e fecha o pool do QueryManager.
//
// origin: ExitCommunication @0x080dee30 (communication.c)
func (cm *Comm) ExitCommunication(t *Threads, conns *connection.Table, game connection.GameEnv, links connection.Links, env ThreadEnv, osys OS) {
	env.Print(printWaitLevel, "Beende alle Verbindungen...\n")
	for c := conns.GetFirstConnection(); c != nil; c = conns.GetNextConnection() {
		env.Signal(c.GetPID(env), sigHUP)
	}
	conns.ProcessConnections(env, game, links)
	env.Print(printWaitLevel, "Alle Verbindungen beendet.\n")
	if t.TCPSocket != -1 {
		if r, errno := osys.Close(t.TCPSocket); r < 0 {
			ioErrorf(env, "ExitCommunication: Fehler %d beim Schlie\xdfen der Socket.\n", errno)
		}
	}
	if t.AcceptorThread != 0 {
		if t.AcceptorThreadPID != 0 {
			env.Signal(t.AcceptorThreadPID, sigHUP)
		}
		env.JoinThread(t.AcceptorThread)
		t.AcceptorThread = 0
	}
	env.ExitQueryManagerPool()
}
