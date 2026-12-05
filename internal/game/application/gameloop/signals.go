package gameloop

import "fmt"

// O tempo e os sinais (main.c, fatia 2): a batida do relógio pelo
// SIGALRM, e o que cada sinal faz com o servidor (desligar, desligar com
// a contagem de 6 minutos, derrubar a thread de escrita, ignorar).

// Handler é o tratador de um sinal.
type Handler int32

// Os tratadores.
const (
	HandlerDefault   Handler = iota // SIG_DFL
	HandlerIgnore                   // SIG_IGN
	HandlerAlarm                    // HandlerSigAlarm
	HandlerHup                      // SigHupHandler
	HandlerTerminate                // DefaultHandler
	HandlerAbort                    // SigAbortHandler
	HandlerUsr1                     // HandlerSigUsr1
)

// Os sinais.
const (
	sigHUP    = 1
	sigINT    = 2
	sigQUIT   = 3
	sigABRT   = 6
	sigUSR1   = 10
	sigUSR2   = 12
	sigPIPE   = 13
	sigALRM   = 14
	sigTERM   = 15
	sigSTKFLT = 16
	sigCHLD   = 17
	sigTSTP   = 20
	sigTTIN   = 21
	sigTTOU   = 22
	sigURG    = 23
	sigXCPU   = 24
	sigXFSZ   = 25
	sigVTALRM = 26
	sigWINCH  = 28
	sigIO     = 29
	sigPWR    = 30
	// os que InitSignalHandler diz querer (o original instala só 21)
	wantedHandlers = 28
	shutdownDelay  = 6 // os minutos da contagem do SIGTERM
)

// SignalEnv é o sistema dos sinais e o que os tratadores pedem.
type SignalEnv interface {
	// Handle instala o tratador (o handler() de mudinc.c): falso na falha.
	Handle(sig int32, h Handler) bool
	// SetTimer arma o SIGALRM para daqui a usec microssegundos (0: desarma).
	SetTimer(usec int32)
	// SignalName é o nome do sinal (sys_siglist).
	SignalName(sig int32) string
	Print(level int32, text string)
	Error(text string)
	AbortWriter()
	EndGame()
	CloseGame()
	LogoutAllPlayers()
	GetRealTime() (hour, minute int32)
	Exit(code int32)
}

// Signals são os contadores dos sinais e o relógio que eles mexem.
//
// origin: SigAlarmCounter, SigUsr1Counter (main.c)
type Signals struct {
	Env          SignalEnv
	Clock        *Clock
	AlarmCounter int32
	Usr1Counter  int32
}

func (s *Signals) arm() {
	s.AlarmCounter++
	s.Env.SetTimer(s.Clock.Beat * 1000)
}

// HandlerSigAlarm conta a batida e arma a próxima.
//
// origin: HandlerSigAlarm @0x0804b780 (main.c)
func (s *Signals) HandlerSigAlarm() { s.arm() }

// TimeReset zera as batidas pendentes.
//
// origin: TimeReset @0x0804b7d0 (main.c)
func (s *Signals) TimeReset() { s.AlarmCounter = 0 }

// InitTime instala o SIGALRM e arma a primeira batida.
//
// origin: InitTime @0x0804b7e0 (main.c)
func (s *Signals) InitTime() {
	s.AlarmCounter = 0
	s.Env.Handle(sigALRM, HandlerAlarm)
	s.arm()
}

// ExitTime desarma o relógio e ignora o SIGALRM.
//
// origin: ExitTime @0x0804b850 (main.c)
func (s *Signals) ExitTime() {
	s.Env.SetTimer(0)
	s.Env.Handle(sigALRM, HandlerIgnore)
}

// SigHupHandler não faz nada.
//
// origin: SigHupHandler @0x0804b8b0 (main.c)
func (s *Signals) SigHupHandler() {}

// SigAbortHandler derruba a thread de escrita.
//
// origin: SigAbortHandler @0x0804b8c0 (main.c)
func (s *Signals) SigAbortHandler() {
	s.Env.Print(1, "SigAbortHandler: schalte Writer-Thread ab.\n")
	s.Env.AbortWriter()
}

// HandlerSigUsr1 conta o SIGUSR1 (os dados novos na rede).
//
// origin: HandlerSigUsr1 @0x0804b8f0 (main.c)
func (s *Signals) HandlerSigUsr1() { s.Usr1Counter++ }

func (s *Signals) describe(sig int32) string {
	text := fmt.Sprintf("SigNr. %d: %s", sig, s.Env.SignalName(sig))
	return text[:min(len(text), 127)]
}

// DefaultHandler desliga o servidor: ignora os sinais de fim, grava o mapa
// (no SIGQUIT, SIGTERM e SIGPWR), e no SIGTERM marca o fim para daqui a
// 6 minutos (com os avisos); nos outros, o fim é já. Sem reinício.
//
// origin: DefaultHandler @0x0804b900 (main.c)
func (s *Signals) DefaultHandler(sig int32) {
	e, c := s.Env, s.Clock
	e.Print(1, fmt.Sprintf("DefaultHandler: Beende Game-Server (%s).\n", s.describe(sig)))
	for _, g := range []int32{sigINT, sigQUIT, sigTERM, sigXCPU, sigXFSZ, sigPWR} {
		e.Handle(g, HandlerIgnore)
	}
	c.SaveMapOn = sig == sigQUIT || sig == sigTERM || sig == sigPWR
	if sig == sigTERM {
		hour, minute := e.GetRealTime()
		c.RebootTime = (hour*60 + minute + shutdownDelay) % minutesPerDay
		e.CloseGame()
	} else {
		e.EndGame()
	}
	c.Reboot = false
}

// ErrorHandler termina o servidor num sinal de erro: o erro, o fim, a
// saída de todos e exit(1).
//
// origin: ErrorHandler @0x0804ba60 (main.c)
func (s *Signals) ErrorHandler(sig int32) {
	e := s.Env
	e.Error(fmt.Sprintf("ErrorHandler: %s\n", s.describe(sig)))
	e.EndGame()
	e.LogoutAllPlayers()
	e.Exit(1)
}

// signalTable são os tratadores que InitSignalHandler instala, na ordem.
var signalTable = []struct {
	sig int32
	h   Handler
}{
	{sigHUP, HandlerHup}, {sigINT, HandlerTerminate}, {sigQUIT, HandlerTerminate}, {sigABRT, HandlerAbort},
	{sigUSR1, HandlerIgnore}, {sigUSR2, HandlerIgnore}, {sigPIPE, HandlerIgnore}, {sigALRM, HandlerIgnore},
	{sigTERM, HandlerTerminate}, {sigSTKFLT, HandlerIgnore}, {sigCHLD, HandlerIgnore}, {sigTSTP, HandlerIgnore},
	{sigTTIN, HandlerIgnore}, {sigTTOU, HandlerIgnore}, {sigURG, HandlerIgnore}, {sigXCPU, HandlerTerminate},
	{sigXFSZ, HandlerTerminate}, {sigVTALRM, HandlerIgnore}, {sigWINCH, HandlerIgnore}, {sigIO, HandlerIgnore},
	{sigPWR, HandlerTerminate},
}

// InitSignalHandler instala os tratadores e diz quantos deram certo
// (contra os 28 que diz querer).
//
// origin: InitSignalHandler @0x0804bad0 (main.c)
func (s *Signals) InitSignalHandler() {
	n := 0
	for _, x := range signalTable {
		if s.Env.Handle(x.sig, x.h) {
			n++
		}
	}
	s.Env.Print(1, fmt.Sprintf("InitSignalHandler: %d Signalhandler eingerichtet (Soll=%d)\n", n, wantedHandlers))
}

// ExitSignalHandler não faz nada.
//
// origin: ExitSignalHandler @0x0804bd40 (main.c)
func (s *Signals) ExitSignalHandler() {}

// Dispatch chama o tratador do sinal que chegou.
func (s *Signals) Dispatch(sig int32, h Handler) {
	switch h {
	case HandlerAlarm:
		s.HandlerSigAlarm()
	case HandlerHup:
		s.SigHupHandler()
	case HandlerTerminate:
		s.DefaultHandler(sig)
	case HandlerAbort:
		s.SigAbortHandler()
	case HandlerUsr1:
		s.HandlerSigUsr1()
	}
}
