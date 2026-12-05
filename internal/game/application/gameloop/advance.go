package gameloop

import "fmt"

// O relógio do jogo (main.c, fatia 1): AdvanceGame anda os contadores das
// criaturas, do cron, das habilidades e da rodada; a cada rodada processa
// as conexões, as respostas das threads e o comando do monitor; a cada
// minuto, as listas, as gravações e os avisos do reinício; e, sem lag,
// move as criaturas.

const (
	creaturesPeriod  = 1750 // os contadores disparam acima destes valores
	cronPeriod       = 1500
	skillsPeriod     = 1250
	roundPeriod      = 1000
	maxMoveDelay     = 999
	lagGraceRounds   = 10
	minutesPerDay    = 1440
	talkBroadcast    = 0x12 // a mensagem a todos do monitor e do reinício
	commandBroadcast = 1
)

// Env é o lado de fora do relógio: os processamentos, a memória
// compartilhada, o tempo e as saídas.
type Env interface {
	ProcessCreatures()
	ProcessCronSystem()
	ProcessSkills()
	SetRoundNr(round uint32)
	ProcessConnections()
	ProcessMonsterhomes()
	ProcessMonsterRaids()
	ProcessCommunicationControl()
	ProcessReaderThreadReplies()
	ProcessWriterThreadReplies()
	GetCommand() int32
	GetCommandBuffer() *string
	SetCommand(cmd int32, text *string)
	BroadcastMessage(mode int32, format string, args ...any)
	// GetAmbiente é a luz do dia: o brilho e a cor.
	GetAmbiente() (brightness, color int32)
	// Connections são as conexões, cada uma com o estado.
	Connections() []Connection
	SendAmbiente(c Connection)
	NetLoadCheck()
	// GetRealTime é a hora e o minuto de agora.
	GetRealTime() (hour, minute int32)
	RefreshCylinders()
	CreatePlayerList(changed bool)
	SavePlayerDataOrder()
	NetLoadSummary()
	WriteKillStatistics()
	CloseGame()
	LogoutAllPlayers()
	SendAll()
	RefreshMap()
	SaveMap()
	EndGame()
	GetRoundForNextMinute() uint32
	CleanupDynamicStrings()
	MoveCreatures(delay int32)
	Log(name, text string)
	Error(text string)
}

// Connection é uma conexão e o estado dela (o TConnection +0x4820).
type Connection struct {
	Ref   any
	State int32
}

// Clock são os contadores do relógio e o que o cerca.
//
// origin: CreaturesTimeCounter, SkillTimeCounter, CronTimeCounter,
// OtherTimeCounter, NextMinute, OldAmbiente, Lag (estáticos de
// AdvanceGame); RoundNr, Beat, RebootTime, Reboot, SaveMapOn (main.c)
type Clock struct {
	Env                            Env
	Creatures, Skills, Cron, Other int32
	NextMinute                     uint32
	OldAmbiente                    int32
	Lag                            bool
	Round                          uint32 // RoundNr
	Beat                           int32  // o tempo da batida (ms)
	RebootTime                     int32  // o minuto do dia do reinício
	Reboot                         bool   // reinício (gravar o jogo) e não desligar
	SaveMapOn                      bool
}

// NewClock é o relógio no começo (o próximo minuto na rodada 60, sem luz
// vista).
func NewClock(env Env) *Clock {
	return &Clock{Env: env, NextMinute: 60, OldAmbiente: -1}
}

// ProcessCommand executa o comando do monitor (só a mensagem a todos) e o
// apaga.
//
// origin: ProcessCommand @0x0804b2d0 (main.c)
func (c *Clock) ProcessCommand() {
	e := c.Env
	cmd := e.GetCommand()
	if cmd == 0 {
		return
	}
	text := e.GetCommandBuffer()
	switch {
	case cmd != commandBroadcast:
		e.Error(fmt.Sprintf("ProcessCommand: Unbekanntes Kommando %d.\n", cmd))
	case text == nil:
		e.Error("ProcessCommand: Text f\xfcr Broadcast ist NULL.\n")
	default:
		e.BroadcastMessage(talkBroadcast, "%s", *text)
	}
	e.SetCommand(0, nil)
}

// AdvanceGame anda o relógio pelo atraso (ms) desde a última batida.
//
// origin: AdvanceGame @0x0804b350 (main.c)
func (c *Clock) AdvanceGame(delay int32) {
	e := c.Env
	c.Skills += delay
	c.Creatures += delay
	c.Cron += delay
	c.Other += delay
	if c.Creatures > creaturesPeriod-1 {
		c.Creatures -= roundPeriod
		e.ProcessCreatures()
	}
	if c.Cron > cronPeriod-1 {
		c.Cron -= roundPeriod
		e.ProcessCronSystem()
	}
	if c.Skills > skillsPeriod-1 {
		c.Skills -= roundPeriod
		e.ProcessSkills()
	}
	if c.Other > roundPeriod-1 {
		c.Other -= roundPeriod
		c.round()
	}
	if delay > c.Beat {
		e.Log("lag", fmt.Sprintf("Verz\xf6gerung %d msec.\n", delay))
	}
	if delay <= maxMoveDelay {
		e.MoveCreatures(delay)
		c.Lag = false
	} else {
		if !c.Lag && c.Round > lagGraceRounds {
			e.Error(fmt.Sprintf("AdvanceGame: Keine Kreaturbewegung wegen Lag (Verz\xf6gerung: %d msec).\n", delay))
		}
		c.Lag = true
	}
	e.SendAll()
}

// round é o que acontece a cada rodada (um segundo).
func (c *Clock) round() {
	e := c.Env
	c.Round++
	e.SetRoundNr(c.Round)
	e.ProcessConnections()
	e.ProcessMonsterhomes()
	e.ProcessMonsterRaids()
	e.ProcessCommunicationControl()
	e.ProcessReaderThreadReplies()
	e.ProcessWriterThreadReplies()
	c.ProcessCommand()
	if brightness, _ := e.GetAmbiente(); brightness != c.OldAmbiente {
		c.OldAmbiente = brightness
		for _, conn := range e.Connections() {
			if uint32(conn.State-3) <= 3 { // os estados do jogo
				e.SendAmbiente(conn)
			}
		}
	}
	if c.Round%10 == 0 {
		e.NetLoadCheck()
	}
	if c.Round >= c.NextMinute {
		c.minute()
	}
	e.CleanupDynamicStrings()
}

// minute é o que acontece a cada minuto: as listas, as gravações e o
// reinício (os avisos de 5, 3 e 1 minuto e, na hora, o fim).
func (c *Clock) minute() {
	e := c.Env
	hour, minute := e.GetRealTime()
	e.RefreshCylinders()
	if minute%5 == 0 {
		e.CreatePlayerList(true)
	}
	if minute%15 == 0 {
		e.SavePlayerDataOrder()
	}
	if minute == 0 {
		e.NetLoadSummary()
	}
	if minute == 55 {
		e.WriteKillStatistics()
	}
	now := hour*60 + minute
	warn := func(in int32, saving, down string) {
		if (now+in)%minutesPerDay != c.RebootTime {
			return
		}
		if c.Reboot {
			e.BroadcastMessage(talkBroadcast, saving)
		} else {
			e.BroadcastMessage(talkBroadcast, down)
		}
		if in == 5 {
			e.CloseGame()
		}
	}
	warn(5, "Server is saving game in 5 minutes.\nPlease come back in 10 minutes.", "Server is going down in 5 minutes.\nPlease log out.")
	warn(3, "Server is saving game in 3 minutes.\nPlease come back in 10 minutes.", "Server is going down in 3 minutes.\nPlease log out.")
	warn(1, "Server is saving game in one minute.\nPlease log out.", "Server is going down in one minute.\nPlease log out.")
	if now == c.RebootTime {
		e.CloseGame()
		e.LogoutAllPlayers()
		e.SendAll()
		if c.Reboot {
			e.RefreshMap()
		}
		e.SaveMap()
		c.SaveMapOn = false
		e.EndGame()
	}
	c.NextMinute = e.GetRoundForNextMinute()
}
