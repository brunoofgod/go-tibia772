package realm

import (
	"errors"
	"fmt"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/brunoofgod/go-tibia772/internal/game/application/gameloop"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/encode"
	"github.com/brunoofgod/go-tibia772/internal/platform/glibcrand"
	"github.com/brunoofgod/go-tibia772/internal/platform/logging"
	"github.com/brunoofgod/go-tibia772/internal/platform/posix"
	"github.com/brunoofgod/go-tibia772/internal/platform/shm"
	"github.com/brunoofgod/go-tibia772/internal/platform/threads"
)

// O ciclo de vida do servidor (main.c) sobre o platform/posix: a thread
// principal com os sinais e o relógio, a memória compartilhada, a trava
// pelo PID, os logs e os módulos. A rede é do módulo network, que o jogo
// não importa: o composition root a injeta em Net.

// Network são os módulos da rede no ciclo de vida (connections.c e
// communication.c).
type Network interface {
	// Init e Exit ligam e desligam InitConnections/InitCommunication e os
	// Exit deles.
	Init(module string) error
	Exit(module string)
	// ReceiveData é o ReceiveData: os comandos que chegaram. O RESULT que
	// escapa de um comando sobe (no original, até o main).
	ReceiveData() error
	// o que a batida pede à rede (R5)
	ProcessConnections() // connections.c
	NetLoadCheck()       // communication.c
	NetLoadSummary()     // communication.c
	SendAll()            // sending.c
	// Connections são as conexões para o sending.c (o GetFirstConnection
	// e o GetNextConnection) e State, o estado de cada uma.
	Connections() []encode.Sink
	State(s encode.Sink) int32
	// o que o TPlayer pede à conexão dele (R7)
	IPAddress(s encode.Sink) string // TConnection::GetIPAddress
	EnterGame(s encode.Sink)        // TConnection::EnterGame
	// Logout é o TConnection::Logout(delay, flag) da conexão.
	Logout(s encode.Sink, delay int32, flag bool)
	// LagDetected é o LagDetected (communication.c).
	LagDetected() bool
	// Die é o TConnection::Die da conexão (o jogador morreu).
	Die(s encode.Sink)
	// o que os comandos do cliente pedem à conexão (R7b)
	Name(s encode.Sink) string                   // TConnection::GetName
	Terminal(s encode.Sink) (typ, version int32) // TConnection::TerminalType e TerminalVersion
}

// netModules são os módulos que vão para Net.
var netModules = map[string]bool{"InitConnections": true, "InitCommunication": true,
	"ExitConnections": true, "ExitCommunication": true}

// runtimeState são as globais do ciclo de vida.
type runtimeState struct {
	Kernel    *posix.Kernel
	Main      *posix.Thread
	SHM       *shm.SHM
	Clock     *gameloop.Clock
	Signals   *gameloop.Signals
	Lifecycle *gameloop.Lifecycle
	Net       Network
	// Stdout é a saída padrão (o puts do banner e o VerboseOutput).
	Stdout io.Writer
	// Exit termina o processo (os.Exit; os testes trocam).
	Exit   func(code int32)
	atExit []func()
	mu     sync.Mutex
}

// NewLifecycle monta o ciclo de vida (o main) sobre o estado.
//
// origin: main @0x0804ca50 (main.c)
func (r *Realm) NewLifecycle() *gameloop.Lifecycle {
	if r.Kernel == nil {
		r.Kernel = posix.New()
	}
	r.Main = r.Kernel.Main()
	if r.Stdout == nil {
		r.Stdout = os.Stdout
	}
	if r.Exit == nil {
		r.Exit = func(code int32) { os.Exit(int(code)) }
	}
	r.SHM = &shm.SHM{Sys: &shm.LocalSysV{}, Mutex: threads.NewSemaphore(1), Stdout: r.Stdout, Logger: r.Log,
		DebugLevel: func() int32 { return r.Config.DebugLevel }, Log: gameLog{r}.Log, Error: r.Log.Error}
	r.Clock = gameloop.NewClock(gameloopEnv{r})
	r.Signals = &gameloop.Signals{Env: signalEnv{r}, Clock: r.Clock}
	r.Lifecycle = &gameloop.Lifecycle{Env: lifecycleEnv{r}, Clock: r.Clock, Signals: r.Signals}
	return r.Lifecycle
}

// RunAtExit roda as funções do atexit, da última para a primeira (o que a
// saída do processo faria).
func (r *Realm) RunAtExit() {
	r.mu.Lock()
	fs := r.atExit
	r.atExit = nil
	r.mu.Unlock()
	for i := len(fs) - 1; i >= 0; i-- {
		fs[i]()
	}
}

// protocol é o protocolo dos logs (estático no original: existe antes do
// InitWriter, que só liga a thread dele).
func (r *Realm) protocol() *logging.Protocol {
	if r.Protocol == nil {
		r.Protocol = r.newProtocol()
	}
	return r.Protocol
}

// syncWorld copia a configuração do mundo (LoadWorldConfig) para as
// globais que os módulos leem.
func (r *Realm) syncWorld() {
	if r.Lifecycle == nil {
		return
	}
	w := r.Lifecycle.World
	r.MaxPlayers, r.WorldType, r.RebootTime = w.MaxPlayers, w.WorldType, r.Clock.RebootTime
}

// lifecycleEnv é o lado de fora do ciclo de vida (gameloop.LifecycleEnv).
type lifecycleEnv struct{ r *Realm }

// ReadConfig lê o .tibia e a batida dele.
func (e lifecycleEnv) ReadConfig() error {
	if err := e.r.ReadConfig(); err != nil {
		return err
	}
	e.r.Beat, e.r.Clock.Beat = e.r.Config.Beat, e.r.Config.Beat
	e.r.Lifecycle.SavePath, e.r.Lifecycle.BinPath = e.r.Path(e.r.Config.SavePath), e.r.Path(e.r.Config.BinPath)
	return nil
}

// QueryManagerPassword é o LoginData do QueryManager: o WorldName (a
// global que o original passa).
func (e lifecycleEnv) QueryManagerPassword() string { return e.r.Config.WorldName }

// SetQueryManagerLoginData é o SetQueryManagerLoginData (query.c).
func (e lifecycleEnv) SetQueryManagerLoginData(appType int32, data string) {
	e.r.QM.Config.SetLoginData(appType, &data)
}

// NewQueryConnection é o TQueryManagerConnection(size) (query.c).
func (e lifecycleEnv) NewQueryConnection(size int32) gameloop.WorldConfigConn {
	return e.r.QM.Connect(size)
}

// InitSHM é o InitSHM (shm.c).
func (e lifecycleEnv) InitSHM(verbose bool) error {
	e.r.SHM.Key = e.r.Config.SHMKey
	return e.r.SHM.InitSHM(verbose)
}

func (e lifecycleEnv) pidLock() *gameloop.PidLock {
	return &gameloop.PidLock{Files: pidFiles{e.r}, SavePath: e.r.Path(e.r.Config.SavePath)}
}

func (e lifecycleEnv) LockGame() error { return e.pidLock().LockGame() } // origin: LockGame (main.c)
func (e lifecycleEnv) UnlockGame()     { e.pidLock().UnlockGame() }      // origin: UnlockGame (main.c)

// InitLog é o InitLog (writer.c).
func (e lifecycleEnv) InitLog(name string) { e.r.protocol().InitLog(&name) }

// SeedRandom é o srand(time(NULL)) do InitAll.
func (e lifecycleEnv) SeedRandom() { e.r.Random = glibcrand.New(uint32(e.r.now().Unix())) }

func (e lifecycleEnv) InitSignalHandler() { e.r.Signals.InitSignalHandler() }

// Init liga o módulo (a rede vai para Net).
func (e lifecycleEnv) Init(module string) error {
	e.r.syncWorld()
	if netModules[module] {
		if e.r.Net == nil {
			return ErrNotWired
		}
		return e.r.Net.Init(module)
	}
	return e.r.InitModule(module)
}

// Exit desliga o módulo.
func (e lifecycleEnv) Exit(module string) {
	switch {
	case netModules[module]:
		if e.r.Net != nil {
			e.r.Net.Exit(module)
		}
	case module == "ExitSHM":
		e.r.SHM.ExitSHM()
	default:
		e.r.ExitModule(module)
	}
}

func (e lifecycleEnv) ExitMap(save bool) { e.r.ExitMap(save) }

func (e lifecycleEnv) Handle(sig int32, h gameloop.Handler) bool { return signalEnv(e).Handle(sig, h) }
func (e lifecycleEnv) SetTimer(usec int32)                       { e.r.Main.SetTimer(usec) }
func (e lifecycleEnv) StartGame()                                { e.r.SHM.StartGame() } // origin: StartGame (shm.c)
func (e lifecycleEnv) EndGame()                                  { e.r.SHM.EndGame() }   // origin: EndGame (shm.c)
func (e lifecycleEnv) GameRunning() bool                         { return e.r.SHM.GameRunning() }
func (e lifecycleEnv) LogoutAllPlayers()                         { e.r.logoutAllPlayers() }

// ReceiveData é o ReceiveData (a rede, R8).
func (e lifecycleEnv) ReceiveData() {
	if e.r.Net == nil {
		return
	}
	if err := e.r.Net.ReceiveData(); err != nil {
		var res result.Result
		if errors.As(err, &res) {
			panic(&gameloop.Exception{Kind: 4, Value: int32(res)})
		}
		panic(err)
	}
}

func (e lifecycleEnv) SigBlock(mask int32)            { e.r.Main.Block(uint32(mask)) }
func (e lifecycleEnv) SigPause()                      { e.r.Main.SigPause() }
func (e lifecycleEnv) Getpid() int32                  { return e.r.Kernel.Getpid() }
func (e lifecycleEnv) Print(level int32, text string) { e.r.Log.Print(level, text) }
func (e lifecycleEnv) Puts(text string)               { io.WriteString(e.r.Stdout, text+"\n") }
func (e lifecycleEnv) Error(text string)              { e.r.Log.Error(text) }
func (e lifecycleEnv) Quit(code int32)                { e.r.Exit(code) }

// AtExit é o atexit.
func (e lifecycleEnv) AtExit(fn func()) {
	e.r.mu.Lock()
	e.r.atExit = append(e.r.atExit, fn)
	e.r.mu.Unlock()
}

// Fork é o fork do daemon: o Go não faz fork, e o processo segue como o
// filho (ADR-008: o daemon é o supervisor).
func (e lifecycleEnv) Fork() int32       { return 0 }
func (e lifecycleEnv) Setsid()           {}
func (e lifecycleEnv) Umask(mask int32)  { posix.Umask(mask) }
func (e lifecycleEnv) Chdir(path string) { _ = os.Chdir(path) }
func (e lifecycleEnv) OpenMax() int32    { return 1024 }

// CloseFD não fecha nada: o daemon do original fecha todos os
// descritores, o que num processo Go fecharia os do runtime (ADR-008).
func (e lifecycleEnv) CloseFD(int32)               {}
func (e lifecycleEnv) FileExists(path string) bool { return fileExists(path) }

// Execv é o execv do reinício.
func (e lifecycleEnv) Execv(path string, args []string) {
	if err := posix.Exec(path, args); err != nil {
		e.r.Log.Error(fmt.Sprintf("Execv: %s\n", err))
	}
}

// logoutAllPlayers é o LogoutAllPlayers: o delete de cada TPlayer, cujo
// destrutor o tira da lista (e a vista da lista é refeita).
func (r *Realm) logoutAllPlayers() {
	if r.Players == nil {
		return
	}
	r.syncOnline().LogoutAll(func(o *player.Online) { // origin: LogoutAllPlayers (crplayer.c)
		if p := r.playerByID(o.ID); p != nil {
			r.deletePlayer(p)
		}
		r.syncOnline()
	})
}

// signalEnv são os sinais (gameloop.SignalEnv).
type signalEnv struct{ r *Realm }

// Handle instala o tratador do sinal na thread principal (o handler() de
// mudinc.c): os tratadores do gameloop rodam no SigPause.
func (e signalEnv) Handle(sig int32, h gameloop.Handler) bool {
	d, fn := posix.Default, func(int32) {}
	switch h {
	case gameloop.HandlerDefault:
	case gameloop.HandlerIgnore:
		d = posix.Ignore
	default:
		d, fn = posix.Handle, func(s int32) { e.r.Signals.Dispatch(s, h) }
	}
	_, ok := e.r.Kernel.SetDisposition(sig, d, fn)
	return ok
}

func (e signalEnv) SetTimer(usec int32)               { e.r.Main.SetTimer(usec) }
func (e signalEnv) SignalName(sig int32) string       { return signalName(sig) }
func (e signalEnv) Print(level int32, text string)    { e.r.Log.Print(level, text) }
func (e signalEnv) Error(text string)                 { e.r.Log.Error(text) }
func (e signalEnv) EndGame()                          { e.r.SHM.EndGame() }
func (e signalEnv) CloseGame()                        { e.r.SHM.CloseGame() } // origin: CloseGame (shm.c)
func (e signalEnv) LogoutAllPlayers()                 { e.r.logoutAllPlayers() }
func (e signalEnv) GetRealTime() (hour, minute int32) { return e.r.realTime() }
func (e signalEnv) Exit(code int32)                   { e.r.Exit(code) }

// AbortWriter é o AbortWriter (writer.c).
func (e signalEnv) AbortWriter() {
	if e.r.Writer != nil {
		e.r.Writer.AbortWriter()
	}
}

// signalNames é o sys_siglist da glibc 2.3 (os nomes do Linux i386).
var signalNames = []string{"Signal 0", "Hangup", "Interrupt", "Quit", "Illegal instruction",
	"Trace/breakpoint trap", "Aborted", "Bus error", "Floating point exception", "Killed", "User defined signal 1",
	"Segmentation fault", "User defined signal 2", "Broken pipe", "Alarm clock", "Terminated", "Stack fault",
	"Child exited", "Continued", "Stopped (signal)", "Stopped", "Stopped (tty input)", "Stopped (tty output)",
	"Urgent I/O condition", "CPU time limit exceeded", "File size limit exceeded", "Virtual timer expired",
	"Profiling timer expired", "Window changed", "I/O possible", "Power failure", "Bad system call"}

func signalName(sig int32) string {
	if sig >= 0 && int(sig) < len(signalNames) {
		return signalNames[sig]
	}
	return "Unknown signal " + strconv.Itoa(int(sig))
}

// pidFiles é o arquivo do PID (gameloop.PidFile).
type pidFiles struct{ r *Realm }

func (f pidFiles) Read(path string) (int32, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	return int32(n), true
}

func (f pidFiles) Write(path string, pid int32) bool {
	return os.WriteFile(path, []byte(fmt.Sprintf("%d\n", pid)), 0o644) == nil
}

func (f pidFiles) Remove(path string) { _ = os.Remove(path) }
func (f pidFiles) Getpid() int32      { return f.r.Kernel.Getpid() }
func (f pidFiles) AtExit(fn func())   { lifecycleEnv(f).AtExit(fn) }
