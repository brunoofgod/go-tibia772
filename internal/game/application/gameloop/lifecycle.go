package gameloop

import (
	"errors"
	"fmt"
)

// O ciclo de vida do servidor (main.c, fatia 3): o arquivo do PID, a
// configuração do mundo, a inicialização e o fim de todos os módulos, o
// laço que espera os sinais, o daemon e o main.

const (
	pidFileName      = "/game.pid"
	rebootScript     = "/reboot-daily"
	worldConfigBuf   = 0x4000
	sigUsr1Mask      = 0x200 // sigblock(sigmask(SIGUSR1))
	defaultOpenFiles = 1024
	daemonUmask      = 0o177
	appTypeGame      = 1
)

// InitError é uma exceção char* da inicialização (InitAll a pega).
type InitError struct{ Text string }

func (e *InitError) Error() string { return e.Text }

// As exceções char* do original.
var (
	ErrAlreadyRunning     = &InitError{"Game-Server is already running, PID file exists."}
	ErrCannotConnectQM    = &InitError{"cannot connect to querymanager"}
	ErrCannotLoadWorldCfg = &InitError{"cannot load world config"}
)

// WorldConfig é a configuração do mundo que vem do QueryManager.
type WorldConfig struct {
	WorldType                       int32
	RebootTime                      int32
	IP                              [4]int32
	Port                            int32
	MaxPlayers, PremiumPlayerBuffer int32
	MaxNewbies, PremiumNewbieBuffer int32
}

// WorldConfigConn é a conexão de LoadWorldConfig ao QueryManager.
type WorldConfigConn interface {
	Connected() bool
	LoadWorldConfig(c *WorldConfig) int32
	Close()
}

// LifecycleEnv é o que o ciclo de vida pede: os módulos, o sistema e as
// saídas. As funções que lançam no original devolvem o erro.
type LifecycleEnv interface {
	ReadConfig() error
	QueryManagerPassword() string
	SetQueryManagerLoginData(appType int32, password string)
	NewQueryConnection(bufferSize int32) WorldConfigConn
	InitSHM(verbose bool) error
	LockGame() error
	UnlockGame()
	InitLog(name string)
	SeedRandom()
	InitSignalHandler()
	Init(module string) error // InitConnections … InitHouses e ApplyPatches, pelo nome
	Exit(module string)       // ExitCr … ExitSHM, pelo nome
	ExitMap(save bool)
	Handle(sig int32, h Handler) bool
	SetTimer(usec int32)
	StartGame()
	EndGame()
	GameRunning() bool
	LogoutAllPlayers()
	ReceiveData()
	SigBlock(mask int32)
	SigPause()
	Getpid() int32
	Print(level int32, text string)
	Puts(text string)
	Error(text string)
	Quit(code int32)
	AtExit(fn func())
	// o daemon
	Fork() int32
	Setsid()
	Umask(mask int32)
	Chdir(path string)
	OpenMax() int32
	CloseFD(fd int32)
	// o reinício
	FileExists(path string) bool
	Execv(path string, args []string)
}

// Lifecycle é o servidor: o relógio, os sinais, os caminhos e as marcas.
//
// origin: BeADaemon, SAVEPATH, BINPATH, WorldType, GameAddress, GamePort,
// MaxPlayers, PremiumPlayerBuffer, MaxNewbies, PremiumNewbieBuffer (main.c
// e config.c)
type Lifecycle struct {
	Env       LifecycleEnv
	Clock     *Clock
	Signals   *Signals
	SavePath  string
	BinPath   string
	BeADaemon bool
	World     WorldConfig
	Address   string // GameAddress
	// Advance anda o relógio no laço (nil: Clock.AdvanceGame).
	Advance func(delay int32)
}

// PidFile é o arquivo do PID (os do sistema).
type PidFile interface {
	// Read lê o número do arquivo (falso: não abriu).
	Read(path string) (pid int32, ok bool)
	// Write cria o arquivo com o número (falso: não abriu).
	Write(path string, pid int32) bool
	Remove(path string)
	Getpid() int32
	// AtExit agenda o UnlockGame para a saída do processo.
	AtExit(fn func())
}

// PidLock é a trava do servidor pelo arquivo SAVEPATH/game.pid.
type PidLock struct {
	Files    PidFile
	SavePath string
}

// UnlockGame apaga o arquivo do PID, se ele é deste processo.
//
// origin: UnlockGame @0x0804bd50 (main.c)
func (l *PidLock) UnlockGame() {
	path := l.SavePath + pidFileName
	if pid, ok := l.Files.Read(path); ok && pid == l.Files.Getpid() {
		l.Files.Remove(path)
	}
}

// LockGame trava o servidor: com o arquivo do PID (de outro número que
// não 0), o erro; sem ele, grava o PID e agenda o UnlockGame.
//
// origin: LockGame @0x0804bfd0 (main.c)
func (l *PidLock) LockGame() error {
	path := l.SavePath + pidFileName
	if pid, ok := l.Files.Read(path); ok {
		if pid != 0 {
			return ErrAlreadyRunning
		}
		return nil // QUIRK: o arquivo com 0 deixa entrar sem gravar o PID
	}
	l.Files.Write(path, l.Files.Getpid())
	l.Files.AtExit(l.UnlockGame)
	return nil
}

// LoadWorldConfig busca a configuração do mundo no QueryManager.
//
// origin: LoadWorldConfig @0x0804c570 (main.c)
func (s *Lifecycle) LoadWorldConfig() error {
	e := s.Env
	conn := e.NewQueryConnection(worldConfigBuf)
	defer conn.Close()
	if !conn.Connected() {
		e.Error("LoadWorldConfig: Kann nicht zum Query-Manager verbinden.\n")
		return ErrCannotConnectQM
	}
	c := s.World
	if conn.LoadWorldConfig(&c) != 0 {
		e.Error("LoadWorldConfig: Kann Konfigurationsdaten nicht holen.\n")
		return ErrCannotLoadWorldCfg
	}
	s.World = c
	s.Clock.RebootTime = c.RebootTime
	addr := fmt.Sprintf("%d.%d.%d.%d", c.IP[0], c.IP[1], c.IP[2], c.IP[3])
	s.Address = addr[:min(len(addr), 15)]
	return nil
}

// initModules são os módulos na ordem de InitAll.
var initModules = []string{"InitConnections", "InitCommunication", "InitStrings", "InitWriter", "InitReader",
	"InitObjects", "InitMap", "InitInfo", "InitMoveUse", "InitMagic", "InitCr", "InitHouses"}

// InitAll inicializa tudo: a configuração, o QueryManager, a memória
// compartilhada, a trava, o log, os sinais, os módulos, o relógio e os
// patches. A exceção char* é o erro e exit(1); as outras passam.
//
// origin: InitAll @0x0804c6d0 (main.c)
func (s *Lifecycle) InitAll() error {
	e := s.Env
	err := s.initAll()
	var ie *InitError
	if errors.As(err, &ie) {
		e.Error(fmt.Sprintf("Initialisierungsfehler: %s\n", ie.Text))
		e.Quit(1)
		return nil
	}
	return err
}

func (s *Lifecycle) initAll() error {
	e := s.Env
	if err := e.ReadConfig(); err != nil {
		return err
	}
	e.SetQueryManagerLoginData(appTypeGame, e.QueryManagerPassword())
	if err := s.LoadWorldConfig(); err != nil {
		return err
	}
	if err := e.InitSHM(!s.BeADaemon); err != nil {
		return err
	}
	if err := e.LockGame(); err != nil {
		return err
	}
	e.InitLog("game")
	e.SeedRandom()
	e.InitSignalHandler()
	for _, m := range initModules {
		if err := e.Init(m); err != nil {
			return err
		}
	}
	s.Signals.InitTime()
	return e.Init("ApplyPatches")
}

// exitModules são os módulos na ordem de ExitAll (o mapa no meio).
var exitModules = []string{"ExitCr", "ExitMagic", "ExitMoveUse", "ExitInfo", "ExitHouses", "", "ExitObjects",
	"ExitReader", "ExitWriter", "ExitStrings", "ExitCommunication", "ExitConnections", "ExitSHM"}

// ExitAll desliga tudo: o fim do jogo, o relógio e os módulos (o mapa é
// gravado se SaveMapOn).
//
// origin: ExitAll @0x0804c820 (main.c)
func (s *Lifecycle) ExitAll() {
	e := s.Env
	e.EndGame()
	s.Signals.ExitTime()
	for _, m := range exitModules {
		if m == "" {
			e.ExitMap(s.Clock.SaveMapOn)
			continue
		}
		e.Exit(m)
	}
}

// LaunchGame roda o jogo: liga o SIGUSR1, começa, e enquanto o jogo roda
// espera os sinais: os dados da rede e as batidas (o atraso é a batida
// vezes as batidas que chegaram). No fim, todos para fora.
//
// origin: LaunchGame @0x0804c8d0 (main.c)
func (s *Lifecycle) LaunchGame() {
	e, sg, c := s.Env, s.Signals, s.Clock
	sg.Usr1Counter = 0
	e.Handle(sigUSR1, HandlerUsr1)
	e.StartGame()
	e.Print(1, fmt.Sprintf("LaunchGame: Game-Server ist bereit (Pid=%d).\n", e.Getpid()))
	c.SaveMapOn = true
	sg.AlarmCounter = 0
	for e.GameRunning() {
		e.SigBlock(sigUsr1Mask)
		for sg.Usr1Counter == 0 && sg.AlarmCounter == 0 {
			e.SigPause()
		}
		if sg.Usr1Counter > 0 {
			sg.Usr1Counter = 0
			e.ReceiveData()
		}
		if n := sg.AlarmCounter; n > 0 {
			sg.AlarmCounter = 0
			if s.Advance != nil {
				s.Advance(n * c.Beat)
			} else {
				c.AdvanceGame(n * c.Beat)
			}
		}
	}
	e.LogoutAllPlayers()
}

// DaemonInit vira daemon: sem nofork, o fork (o pai sai; a falha é 1) e a
// sessão nova; a máscara 0177, o diretório SAVEPATH e todos os arquivos
// fechados.
//
// origin: DaemonInit @0x0804c9c0 (main.c)
func (s *Lifecycle) DaemonInit(noFork bool) int32 {
	e := s.Env
	if !noFork {
		pid := e.Fork()
		if pid < 0 {
			return 1
		}
		if pid != 0 {
			e.Quit(0)
			return 0
		}
		e.Setsid()
	}
	e.Umask(0)
	e.Umask(daemonUmask)
	e.Chdir(s.SavePath)
	n := e.OpenMax()
	if n < 0 {
		n = defaultOpenFiles
	}
	for fd := int32(0); fd < n; fd++ {
		e.CloseFD(fd)
	}
	return 0
}

// Exception é uma exceção que escapou do jogo até o main.
type Exception struct {
	Kind  int // 2: std::exception, 3: char*, 4: int (RESULT), outro: desconhecida
	Text  string
	Value int32
}

func (x *Exception) Error() string { return x.Text }

// Main é o main: os argumentos ("daemon", "nofork"), o banner, o daemon,
// a inicialização, o jogo e, no fim, o reinício pelo script ou o fim. A
// exceção que escapa é o erro e nada de reinício.
//
// origin: main @0x0804ca50 (main.c)
func (s *Lifecycle) Main(args []string) int32 {
	e, c := s.Env, s.Clock
	noFork := false
	s.BeADaemon, c.Reboot = false, true
	for _, a := range args[1:] {
		switch a {
		case "daemon":
			s.BeADaemon = true
		case "nofork":
			noFork = true
		}
	}
	if !s.BeADaemon {
		e.Puts("Tibia Game-Server\n(c) by CIP Productions, 2003.\n")
	} else if s.DaemonInit(noFork) != 0 {
		return 2
	}
	if err := s.run(); err != nil {
		var x *Exception
		if !errors.As(err, &x) {
			x = &Exception{}
		}
		switch x.Kind {
		case 2:
			e.Error(fmt.Sprintf("main: Nicht abgefangene Exception %s.\n", x.Text))
		case 3:
			e.Error(fmt.Sprintf("main: Nicht abgefangene Exception \"%s\".\n", x.Text))
		case 4:
			e.Error(fmt.Sprintf("main: Nicht abgefangene Exception %d.\n", x.Value))
		default:
			e.Error("main: Nicht abgefangene Exception unbekannten Typs.\n")
		}
		c.Reboot = false
	}
	if !c.Reboot {
		e.Print(1, "Beende Game-Server...\n")
		return 0
	}
	e.UnlockGame()
	script := s.BinPath + rebootScript
	if e.FileExists(script) {
		s.ExitAll()
		e.Print(1, "Starte Game-Server neu...\n")
		e.Execv(script, args)
	}
	e.Print(1, "Reboot-Skript existiert nicht.\n")
	return 0
}

// run é o meio do main: a inicialização (a exceção que não é char* não é
// pega: o pânico sai do main), o ExitAll na saída e o jogo, a parte
// protegida (a exceção que escapa do jogo, o pânico *Exception, volta como
// o erro).
func (s *Lifecycle) run() error {
	if err := s.InitAll(); err != nil {
		panic(err)
	}
	return s.protect(func() {
		s.Env.AtExit(s.ExitAll)
		s.LaunchGame()
	})
}

func (s *Lifecycle) protect(fn func()) (err error) {
	defer func() {
		if r := recover(); r != nil {
			x, ok := r.(*Exception)
			if !ok {
				panic(r)
			}
			err = x
		}
	}()
	fn()
	return nil
}
