package realm

import (
	"fmt"
	"math"
	"time"

	"github.com/brunoofgod/go-tibia772/internal/game/application/chat"
	"github.com/brunoofgod/go-tibia772/internal/game/application/gameloop"
	"github.com/brunoofgod/go-tibia772/internal/game/application/itemaction"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/gameclock"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/encode"
)

// O laço do jogo (gameloop.Env, R5): o que o AdvanceGame chama a cada
// batida, a cada rodada e a cada minuto. O que é da rede (as conexões, o
// envio e a carga) vai para Net; o resto delega para o código portado.

// loopState são as globais do laço que não são do relógio.
type loopState struct {
	// Now é a hora de parede (nil: time.Now; os testes trocam).
	Now func() time.Time
	// Location é o fuso do localtime() (o TZ do processo; nil: time.Local).
	Location *time.Location
	refresh  *itemaction.Refresher
	comm     *chat.Communication
	enc      *encode.Encoder
}

// now é o time() do original.
func (r *Realm) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// location é o fuso do localtime().
func (r *Realm) location() *time.Location {
	if r.Location != nil {
		return r.Location
	}
	return time.Local
}

// realTime é a hora e o minuto de agora no fuso do servidor.
//
// origin: GetRealTime @0x08053e20 (time.c)
func (r *Realm) realTime() (hour, minute int32) { return r.gameClock().RealTime() }

// clockSource é a hora de parede para o gameclock.
type clockSource struct{ r *Realm }

func (s clockSource) Now() time.Time { return s.r.now() }

// gameClock é o time.c sobre a rodada de agora (o localtime do original).
func (r *Realm) gameClock() *gameclock.Clock {
	c := gameclock.NewClock(clockSource{r}, r.location())
	c.SetRound(r.Round)
	return c
}

// refresher é o refresh e os patches do mapa (operate.c). RefreshX e
// RefreshY são os estáticos de RefreshCylinders, que começam em INT_MAX (o
// .data): a primeira passada volta ao começo do mapa.
func (r *Realm) refresher() *itemaction.Refresher {
	if r.refresh == nil {
		r.refresh = &itemaction.Refresher{Op: r.operator(), Config: r.MapConfig,
			RefreshX: math.MaxInt32, RefreshY: math.MaxInt32,
			DeleteMonster:   func(*creature.Creature) { panic(notWired("TMonster::~TMonster (refresh)")) }, // R6
			LoadSectorOrder: func(x, y, z int32) { r.Reader.Queues.LoadSectorOrder(x, y, z) },              // origin: LoadSectorOrder (reader.c)
			Houses:          r.Rents.Cleanup,
			StartLogout:     func(*creature.Creature, bool, bool) { panic(notWired("TCreature::StartLogout")) }, // R7
		}
	}
	return r.refresh
}

// communication são as falas guardadas para as denúncias (operate.c).
func (r *Realm) communication() *chat.Communication {
	if r.comm == nil {
		r.comm = &chat.Communication{MaxPlayers: r.MaxPlayers, Now: func() uint32 { return uint32(r.now().Unix()) },
			Strings: r.Strings, Log: r.Log,
			CheckRight: func(uint32, int32) bool { panic(notWired("CheckRight (chat)")) }} // R7
	}
	return r.comm
}

// encoder é o sending.c (o contador de campos vazios é global).
func (r *Realm) encoder() *encode.Encoder {
	if r.enc == nil {
		r.enc = encode.NewEncoder(r.Log)
	}
	return r.enc
}

// broadcast é o BroadcastMessage (sending.c) a todos os que estão no jogo.
func (r *Realm) broadcast(mode int32, text string) {
	r.encoder().BroadcastMessage(mode, text, sessionEnv{r})
}

// gameloopEnv é o laço do jogo (gameloop.Env).
type gameloopEnv struct{ r *Realm }

func (e gameloopEnv) ProcessCreatures() { // origin: ProcessCreatures (crmain.c)
	e.r.Registry.ProcessCreatures(crEnv(e), e.r.Store, e.r.virtuals)
}
func (e gameloopEnv) ProcessCronSystem() { e.r.operator().ProcessCron() } // origin: ProcessCronSystem (operate.c)
func (e gameloopEnv) ProcessSkills()     { e.r.Registry.ProcessSkills() } // origin: ProcessSkills (crmain.c)

// SetRoundNr põe a rodada na SHM e na global que o jogo lê (RoundNr).
func (e gameloopEnv) SetRoundNr(round uint32) {
	e.r.Round = round
	e.r.SHM.SetRoundNr(round) // origin: SetRoundNr (shm.c)
}

func (e gameloopEnv) ProcessConnections() { e.r.Net.ProcessConnections() } // origin: ProcessConnections (connections.c)
func (e gameloopEnv) ProcessMonsterhomes() { // origin: ProcessMonsterhomes (crnonpl.c)
	e.r.Homes.Process(&e.r.Nonplayers, homeEnv(e))
}

// ProcessMonsterRaids: o RESULT que o original lança sai como a exceção.
func (e gameloopEnv) ProcessMonsterRaids() { // origin: ProcessMonsterRaids (crmain.c)
	if res := e.r.Registry.ProcessRaids(&e.r.RaidQueue, raidEnv(e)); res != result.NoError {
		panic(&gameloop.Exception{Kind: 4, Value: int32(res)})
	}
}

func (e gameloopEnv) ProcessCommunicationControl() { e.r.communication().Process() } // origin: ProcessCommunicationControl (operate.c)

// ProcessReaderThreadReplies: o setor vai para o RefreshSector e o
// personagem para o SendMails (os ponteiros que o AdvanceGame passa).
func (e gameloopEnv) ProcessReaderThreadReplies() { // origin: ProcessReaderThreadReplies (reader.c)
	e.r.Reader.ProcessReaderThreadReplies(
		func(x, y, z int32, data []byte, size int32) { e.r.refresher().RefreshSector(x, y, z, data[:size]) }, // origin: RefreshSector (operate.c)
		func(d *player.Data) { e.r.MoveUse.SendMails(d, mailEnv(e)) })                                        // origin: SendMails (moveuse.c)
}

func (e gameloopEnv) ProcessWriterThreadReplies() { // origin: ProcessWriterThreadReplies (writer.c)
	e.r.Writer.Queues.ProcessWriterThreadReplies(replyEnv(e))
}

func (e gameloopEnv) GetCommand() int32 { return e.r.SHM.GetCommand() } // origin: GetCommand (shm.c)

// GetCommandBuffer é o texto do comando até o NUL (nil sem comando).
func (e gameloopEnv) GetCommandBuffer() *string { // origin: GetCommandBuffer (shm.c)
	b := e.r.SHM.GetCommandBuffer()
	if b == nil {
		return nil
	}
	n := 0
	for n < len(b) && b[n] != 0 {
		n++
	}
	s := string(b[:n])
	return &s
}

func (e gameloopEnv) SetCommand(cmd int32, text *string) { e.r.SHM.SetCommand(cmd, text) } // origin: SetCommand (shm.c)

func (e gameloopEnv) BroadcastMessage(mode int32, format string, args ...any) { // origin: BroadcastMessage (sending.c)
	e.r.broadcast(mode, fmt.Sprintf(format, args...))
}

func (e gameloopEnv) GetAmbiente() (brightness, color int32) { return e.r.gameClock().AmbientLight() } // origin: GetAmbiente (time.c)

// Connections são as conexões da rede, cada uma com o estado.
func (e gameloopEnv) Connections() []gameloop.Connection {
	ss := e.r.Net.Connections()
	cs := make([]gameloop.Connection, len(ss))
	for i, s := range ss {
		cs[i] = gameloop.Connection{Ref: s, State: e.r.Net.State(s)}
	}
	return cs
}

func (e gameloopEnv) SendAmbiente(c gameloop.Connection) { // origin: SendAmbiente (sending.c)
	encode.SendAmbiente(c.Ref.(encode.Sink), sessionEnv(e))
}

func (e gameloopEnv) NetLoadCheck()                     { e.r.Net.NetLoadCheck() }   // origin: NetLoadCheck (communication.c)
func (e gameloopEnv) NetLoadSummary()                   { e.r.Net.NetLoadSummary() } // origin: NetLoadSummary (communication.c)
func (e gameloopEnv) SendAll()                          { e.r.Net.SendAll() }        // origin: SendAll (sending.c)
func (e gameloopEnv) GetRealTime() (hour, minute int32) { return e.r.realTime() }
func (e gameloopEnv) RefreshCylinders()                 { e.r.refresher().RefreshCylinders() } // origin: RefreshCylinders (operate.c)

func (e gameloopEnv) CreatePlayerList(changed bool) { // origin: CreatePlayerList (crplayer.c)
	m := e.r.Players
	e.r.syncOnline().CreateList(changed, m.Rights, m.Order, m.Now)
}

func (e gameloopEnv) SavePlayerDataOrder() { e.r.Writer.Queues.SavePlayerDataOrder() }   // origin: SavePlayerDataOrder (writer.c)
func (e gameloopEnv) WriteKillStatistics() { e.r.Kills.Write(e.r.Races, e.r.killOrder) } // origin: WriteKillStatistics (crmain.c)
func (e gameloopEnv) CloseGame()           { e.r.SHM.CloseGame() }                       // origin: CloseGame (shm.c)
func (e gameloopEnv) EndGame()             { e.r.SHM.EndGame() }                         // origin: EndGame (shm.c)
func (e gameloopEnv) LogoutAllPlayers()    { e.r.logoutAllPlayers() }

func (e gameloopEnv) RefreshMap() { // origin: RefreshMap (operate.c)
	e.r.Sectors.RefreshMap(e.r.Store, fileExists, e.r.refresher().Refreshable)
}

func (e gameloopEnv) SaveMap() { e.r.Sectors.Save(e.r.Store) } // origin: SaveMap (map.c)

func (e gameloopEnv) GetRoundForNextMinute() uint32 { return e.r.gameClock().NextMinuteRound() } // origin: GetRoundForNextMinute (time.c)

// CleanupDynamicStrings: o original registra cada texto sem o fim e segue.
func (e gameloopEnv) CleanupDynamicStrings() { // origin: CleanupDynamicStrings (strings.c)
	for _, err := range e.r.Strings.Cleanup() {
		e.r.Log.Error(err.Error())
	}
}

func (e gameloopEnv) MoveCreatures(delay int32) { e.r.Registry.MoveCreatures(crEnv(e), delay) } // origin: MoveCreatures (crmain.c)
func (e gameloopEnv) Log(name, text string)     { gameLog(e).Log(name, text) }
func (e gameloopEnv) Error(text string)         { e.r.Log.Error(text) }

// os adaptadores do laço; os métodos que ainda não são chamados vêm de
// stubs_gen.go.
type (
	// crEnv é o lado de fora do registro das criaturas (creature.Env).
	crEnv struct{ r *Realm }
	// execEnv é o TCreature::Execute (creature.ExecEnv).
	execEnv struct{ r *Realm }
	// crVirtuals são os métodos virtuais da criatura concreta.
	crVirtuals struct {
		r *Realm
		c *creature.Creature
	}
	raidEnv struct{ r *Realm }
	// damageEnv é o mundo do TCreature::Damage (creature.DamageEnv).
	damageEnv  struct{ r *Realm }
	replyEnv   struct{ r *Realm }
	mailEnv    struct{ r *Realm }
	sessionEnv struct{ r *Realm }
)

func (r *Realm) virtuals(c *creature.Creature) creature.Virtuals { return crVirtuals{r, c} }

func (e crEnv) Round() uint32            { return e.r.Round }
func (e crEnv) Milliseconds() uint32     { return e.r.Milliseconds }
func (e crEnv) SetMilliseconds(v uint32) { e.r.Milliseconds = v }
func (e crEnv) WorldType() int32         { return e.r.WorldType }
func (e crEnv) GameEnding() bool         { return e.r.SHM.GameEnding() } // origin: GameEnding (shm.c)
func (e crEnv) Execute(c *creature.Creature) { // origin: TCreature::Execute (cract.c)
	e.r.Registry.Execute(c, e.r.Races, execEnv(e))
}

func (e raidEnv) Round() uint32                  { return e.r.Round }
func (e raidEnv) Random(min, max int32) int32    { return e.r.random(min, max) }
func (e raidEnv) Print(level int32, text string) { e.r.Log.Print(level, text) }
func (e raidEnv) BroadcastMessage(mode int32, format, arg string) {
	e.r.broadcast(mode, fmt.Sprintf(format, arg))
}

// BroadcastMessage: o texto da resposta vai como o formato, sem argumentos.
func (e replyEnv) BroadcastMessage(mode int32, format string) { e.r.broadcast(mode, format) }

func (e sessionEnv) Ambiente() (brightness, color int32) { return e.r.gameClock().AmbientLight() } // origin: GetAmbiente (time.c)
func (e sessionEnv) Beat() int32                         { return e.r.Beat }
func (e sessionEnv) Connections() []encode.Sink          { return e.r.Net.Connections() }
func (e sessionEnv) State(s encode.Sink) int32           { return e.r.Net.State(s) }
