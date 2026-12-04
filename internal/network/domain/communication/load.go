package communication

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/network/domain/connection"
)

// A carga da rede (communication.c, fatia 1): os bytes enviados e recebidos,
// o histórico de 360 rodadas da carga por jogador, o lag e o adiamento das
// contas grátis.

// HistorySize é o tamanho do histórico da carga (uma entrada por rodada).
const HistorySize = 360

const (
	lagWarmup          = 3599 // rodadas antes da primeira detecção
	lagMinPlayers      = 49   // jogadores online: a partir de 50
	lagDuration        = 30   // rodadas de lag depois da detecção
	lagFreeAdmission   = 60   // rodadas sem contas grátis (sem o buffer premium)
	lagAdmissionFactor = 30
	logNetload         = "netload"
	logGame            = "game"
)

// Env é o lado de fora da comunicação: a rodada, os logs, os prints e os
// contadores do jogo.
type Env interface {
	Round() uint32
	InitLog(name string)
	Log(file, text string)
	Print(level int32, text string)
	PlayersOnline() int32
	NewbiesOnline() int32
	OrderBufferSpace() int32
}

// Locker é o semáforo CommunicationThreadMutex (a infraestrutura dá um
// sync.Mutex).
type Locker interface {
	Lock()
	Unlock()
}

// Config são os limites do servidor (lidos da configuração).
//
// origin: MaxPlayers, PremiumPlayerBuffer, MaxNewbies, PremiumNewbieBuffer
type Config struct {
	MaxPlayers          int32
	PremiumPlayerBuffer int32
	MaxNewbies          int32
	PremiumNewbieBuffer int32
}

// Comm é o estado global de communication.c.
type Comm struct {
	Config
	Mutex Locker // CommunicationThreadMutex (nil: sem trava)

	LoadHistory        [HistorySize]int32
	LoadHistoryPointer int32
	TotalLoad          int32
	TotalSend          int32
	TotalRecv          int32
	LastRecv           int32 // NetLoadCheck()::LastRecv
	LagEnd             uint32
	// EarliestFreeAccountAdmissionRound: as contas grátis só entram a
	// partir desta rodada (depois do lag)
	EarliestFreeAccountAdmissionRound uint32

	ActiveConnections int32

	Waitinglist Waitinglist
}

func (c *Comm) lock() {
	if c.Mutex != nil {
		c.Mutex.Lock()
	}
}

func (c *Comm) unlock() {
	if c.Mutex != nil {
		c.Mutex.Unlock()
	}
}

// InitLoadHistory zera o histórico, os contadores, o lag e o adiamento, e
// abre o log "netload".
//
// origin: InitLoadHistory @0x080dbe10 (communication.c)
func (c *Comm) InitLoadHistory(env Env) {
	c.LoadHistory = [HistorySize]int32{}
	c.LoadHistoryPointer, c.TotalLoad, c.TotalSend, c.TotalRecv = 0, 0, 0, 0
	c.LagEnd, c.EarliestFreeAccountAdmissionRound = 0, 0
	env.InitLog(logNetload)
}

// LagDetected diz se o lag detectado ainda dura.
//
// origin: LagDetected @0x080dbe70 (communication.c)
func (c *Comm) LagDetected(env Env) bool { return env.Round() <= c.LagEnd }

// NetLoad soma os bytes enviados (sent) ou recebidos.
//
// origin: NetLoad @0x080dbe90 (communication.c)
func (c *Comm) NetLoad(amount int32, sent bool) {
	c.lock()
	defer c.unlock()
	if sent {
		c.TotalSend += amount
	} else {
		c.TotalRecv += amount
	}
}

// NetLoadSummary escreve os bytes enviados e recebidos no log "netload" e
// zera os dois.
//
// origin: NetLoadSummary @0x080dbee0 (communication.c)
func (c *Comm) NetLoadSummary(env Env) {
	c.lock()
	defer c.unlock()
	env.Log(logNetload, fmt.Sprintf("gesendet:  %d Bytes.\n", c.TotalSend))
	env.Log(logNetload, fmt.Sprintf("empfangen: %d Bytes.\n", c.TotalRecv))
	c.TotalSend, c.TotalRecv = 0, 0
}

// NetLoadCheck guarda a carga recebida por jogador desde a última rodada no
// histórico. Depois da primeira hora e com 50 jogadores ou mais, a carga
// abaixo da metade da média do histórico é o lag: o log, 30 rodadas de lag, as contas
// grátis adiadas (pela lotação acima do buffer premium, ou 60 rodadas sem
// ele) e o ping de emergência em cada conexão dos estados 3 a 6.
//
// origin: NetLoadCheck @0x080dbf50 (communication.c)
func (c *Comm) NetLoadCheck(env Env, conns *connection.Table, cenv connection.Env, ping func(*connection.Conn)) {
	delta := c.TotalRecv - c.LastRecv
	c.LastRecv = c.TotalRecv
	if delta < 0 {
		return
	}
	if n := env.PlayersOnline(); n != 0 {
		delta /= n
	} else {
		delta = 0
	}
	p := c.LoadHistoryPointer
	c.TotalLoad += delta - c.LoadHistory[p]
	c.LoadHistory[p] = delta
	if p++; p == HistorySize {
		p = 0
	}
	c.LoadHistoryPointer = p
	if env.Round() <= lagWarmup || env.PlayersOnline() <= lagMinPlayers || delta >= c.TotalLoad/(2*HistorySize) {
		return
	}
	env.Log(logGame, "Lag erkannt!\n")
	c.LagEnd = env.Round() + lagDuration
	wait := int32(lagFreeAdmission)
	if b := c.PremiumPlayerBuffer; b != 0 {
		wait = (env.PlayersOnline() - (c.MaxPlayers - 2*b)) * lagAdmissionFactor / b
	}
	if until := env.Round() + uint32(wait); c.EarliestFreeAccountAdmissionRound < until {
		c.EarliestFreeAccountAdmissionRound = until
	}
	for k := conns.GetFirstConnection(); k != nil; k = conns.GetNextConnection() {
		if k.State >= connection.StateLogin && k.State <= connection.StateLogout {
			k.EmergencyPing(cenv, ping)
		}
	}
}

// IncrementActiveConnections conta uma conexão ativa a mais.
//
// origin: IncrementActiveConnections @0x080de220 (communication.c)
func (c *Comm) IncrementActiveConnections() {
	c.lock()
	c.ActiveConnections++
	c.unlock()
}

// DecrementActiveConnections conta uma conexão ativa a menos.
//
// origin: DecrementActiveConnections @0x080de250 (communication.c)
func (c *Comm) DecrementActiveConnections() {
	c.lock()
	c.ActiveConnections--
	c.unlock()
}
