package gameclock

import (
	"time"

	"github.com/brunoofgod/go-tibia772/internal/kernel"
)

// Duração de um dia do jogo e unidades derivadas, em segundos reais.
//
// Um dia do jogo dura uma hora real: cada hora do jogo dura 150 s e cada
// minuto do jogo, 2,5 s (2 minutos do jogo a cada 5 segundos reais).
const (
	realSecondsPerGameHour = 150
	secondsPerDay          = 86400
	secondsPerHour         = 3600
)

// Clock é o relógio do jogo. Ele lê a hora de parede de um kernel.Clock,
// converte para o fuso do servidor (o localtime() do original) e guarda o
// número da rodada atual (RoundNr).
//
// RoundNr conta segundos de servidor: GetRoundAtTime soma a ele uma
// diferença em segundos reais. Ele só é avançado pelo game loop.
//
// Como todo o domínio, Clock pertence ao goroutine do game loop e não é
// seguro para uso concorrente (ADR-006).
type Clock struct {
	source   kernel.Clock
	location *time.Location
	round    uint32
}

// NewClock cria o relógio do jogo. location é o fuso que o original usaria
// em localtime() (variável TZ do processo); nil significa UTC.
func NewClock(source kernel.Clock, location *time.Location) *Clock {
	if location == nil {
		location = time.UTC
	}
	return &Clock{source: source, location: location}
}

// Round devolve o número da rodada atual.
//
// origin: RoundNr (time.c:12)
func (c *Clock) Round() uint32 { return c.round }

// SetRound define o número da rodada atual. Usado pelo game loop e por testes.
//
// origin: RoundNr (time.c:12)
func (c *Clock) SetRound(round uint32) { c.round = round }

// wallTime replica time() seguido de localtime(): o time_t do original tem
// 32 bits com sinal, então o instante é truncado antes da conversão.
//
// QUIRK: depois de 2038-01-19 o time_t de 32 bits dá a volta, como no
// binário original.
func (c *Clock) wallTime() (unix int32, local time.Time) {
	unix = int32(c.source.Now().Unix())
	return unix, time.Unix(int64(unix), 0).In(c.location)
}

// RealTime devolve hora e minuto reais no fuso do servidor.
//
// origin: GetRealTime @0x08053e20 (time.c:67)
func (c *Clock) RealTime() (hour, minute int32) {
	_, t := c.wallTime()
	return int32(t.Hour()), int32(t.Minute())
}

// GameTime devolve hora e minuto do jogo.
//
// O dia do jogo começa a cada hora real cheia: hora = s/150 e
// minuto = (s%150)*2/5, com s = segundos decorridos na hora real.
//
// origin: GetTime @0x08053d90 (time.c:56)
func (c *Clock) GameTime() (hour, minute int32) {
	_, t := c.wallTime()
	return gameTimeOf(int32(t.Minute()), int32(t.Second()))
}

func gameTimeOf(realMinute, realSecond int32) (hour, minute int32) {
	s := realMinute*60 + realSecond
	return s / realSecondsPerGameHour, (s % realSecondsPerGameHour) * 2 / 5
}

// Date devolve a data do calendário do jogo, com os nomes do original:
//
//   - year:  semanas desde a época Unix, contadas em UTC: (t/86400 + 4) / 7;
//   - cycle: dia da semana real no fuso do servidor (0 = domingo);
//   - day:   hora real no fuso do servidor (sim, a hora: tm_hour).
//
// QUIRK: year ignora o fuso, mas cycle e day o usam. Perto da meia-noite
// de domingo eles podem discordar entre si; isso é preservado.
//
// origin: GetDate @0x08053d10 (time.c:43)
func (c *Clock) Date() (year, cycle, day int32) {
	unix, t := c.wallTime()
	return (unix/secondsPerDay + 4) / 7, int32(t.Weekday()), int32(t.Hour())
}

// AmbientLight devolve brilho e cor da luz ambiente para a hora atual do jogo.
//
// origin: GetAmbiente @0x08053c00 (time.c:19)
func (c *Clock) AmbientLight() (brightness, color int32) {
	return AmbientLightAt(c.GameTime())
}

// Níveis de luz do original (brilho 0–255, cor no formato do cliente 7.72).
const (
	colorNight    = 0xD7 // 215
	colorTwilight = 0xAD // 173, amanhecer
	colorDusk     = 0xD0 // 208, entardecer
)

// AmbientLightAt devolve brilho e cor da luz para uma hora do jogo.
//
// A noite (00:00–00:59 e depois de 23:00) tem brilho 51; o amanhecer sobe em
// degraus de hora em hora até 04:00; o dia (04:00–20:00) tem brilho 255; o
// entardecer desce em degraus a partir de 20:01.
//
// origin: GetAmbiente @0x08053c00 (time.c:19)
func AmbientLightAt(gameHour, gameMinute int32) (brightness, color int32) {
	m := gameHour*60 + gameMinute // minuto do dia do jogo
	switch {
	case m <= 59:
		return 0x33, colorNight
	case m <= 119:
		return 0x66, colorNight
	case m <= 179:
		return 0x99, colorTwilight
	case m <= 239:
		return 0xCC, colorTwilight
	case m > 1380:
		return 0x33, colorNight
	case m > 1320:
		return 0x66, colorNight
	case m > 1260:
		return 0x99, colorDusk
	case m > 1200:
		return 0xCC, colorDusk
	default:
		return 0xFF, colorNight
	}
}

// RoundAt devolve a rodada em que o relógio real do servidor chega a
// hour:minute (hoje, ou amanhã se já passou). Usado para agendar eventos
// diários, como o reboot.
//
// Toda a aritmética é int32 com overflow, como no original; o resultado é
// somado a RoundNr em uint32.
//
// origin: GetRoundAtTime @0x08053e60 (time.c:78)
func (c *Clock) RoundAt(hour, minute int32) uint32 {
	_, t := c.wallTime()
	return c.round + uint32(secondsUntil(t, hour, minute))
}

func secondsUntil(t time.Time, hour, minute int32) int32 {
	// Operandos int32: as multiplicações dão a volta como o imul de 32 bits.
	delta := (hour-int32(t.Hour()))*secondsPerHour + (minute-int32(t.Minute()))*60 - int32(t.Second())
	if delta < 0 {
		delta += secondsPerDay
	}
	return delta
}

// NextMinuteRound devolve a rodada do início do próximo minuto real, mais
// meio minuto, normalizada para o intervalo [RoundNr+30, RoundNr+90].
//
// QUIRK: o original chama time() e localtime() duas vezes (uma para ler o
// minuto, outra dentro do cálculo de GetRoundAtTime embutido). Se o segundo
// virar entre as duas leituras, o resultado reflete isso. Os laços de
// normalização usam comparação sem sinal com overflow de 32 bits.
//
// QUIRK: com RoundNr entre 0xFFFFFFA6 e 0xFFFFFFE1 a janela
// [RoundNr+30, RoundNr+90] cruza o overflow e o primeiro laço nunca
// termina, no original e aqui. Como RoundNr conta segundos, isso exigiria
// cerca de 136 anos de uptime. Preservado por fidelidade (P2).
//
// origin: GetRoundForNextMinute @0x08053ed0 (time.c:90)
func (c *Clock) NextMinuteRound() uint32 {
	_, first := c.wallTime()
	hour, minute := int32(first.Hour()), int32(first.Minute())+1
	_, second := c.wallTime()

	round := c.round + uint32(secondsUntil(second, hour, minute)) + 30
	low, high := c.round+30, c.round+90
	for round < low {
		round += 60
	}
	for round > high {
		round -= 60
	}
	return round
}
