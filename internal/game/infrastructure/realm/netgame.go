package realm

import (
	"fmt"
	"github.com/brunoofgod/go-tibia772/internal/kernel"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/decode"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/encode"
	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
)

// O jogo como a rede o vê (R8): o network/infrastructure/dispatch.Game, só
// com os tipos do protocolo e primitivos. As threads da comunicação chamam
// parte disto (o login, o pool, os contadores); como no original, elas
// leem o estado do jogo sem a trava dele.

// NetGame é a fachada do jogo para a rede.
type NetGame struct{ r *Realm }

// NetGame dá a fachada do jogo para a rede.
func (r *Realm) NetGame() NetGame { return NetGame{r} }

// o relógio, os logs e o estado do jogo

func (g NetGame) Round() uint32                  { return g.r.Round }
func (g NetGame) Error(text string)              { g.r.Log.Error(text) }
func (g NetGame) Print(level int32, text string) { g.r.Log.Print(level, text) }
func (g NetGame) Log(file, text string)          { gameLog(g).Log(file, text) }
func (g NetGame) InitLog(name string)            { g.r.protocol().InitLog(&name) }     // origin: InitLog (writer.c)
func (g NetGame) GameRunning() bool              { return g.r.SHM.GameRunning() }      // origin: GameRunning (shm.c)
func (g NetGame) GameStarting() bool             { return g.r.SHM.GameStarting() }     // origin: GameStarting (shm.c)
func (g NetGame) GameEnding() bool               { return g.r.SHM.GameEnding() }       // origin: GameEnding (shm.c)
func (g NetGame) GameThreadPID() int32           { return g.r.SHM.GetGameThreadPID() } // origin: GetGameThreadPID (shm.c)
func (g NetGame) CheckRight(id uint32, right int32) bool {
	return g.r.checkRight(id, right) // origin: CheckRight (info.c)
}
func (g NetGame) Rand() uint32            { return uint32(g.r.Random.Int31()) }              // origin: rand (glibc)
func (g NetGame) PlayersOnline() int32    { return g.r.SHM.GetPlayersOnline() }              // origin: GetPlayersOnline (shm.c)
func (g NetGame) NewbiesOnline() int32    { return g.r.SHM.GetNewbiesOnline() }              // origin: GetNewbiesOnline (shm.c)
func (g NetGame) OrderBufferSpace() int32 { return g.r.Writer.Queues.GetOrderBufferSpace() } // origin: GetOrderBufferSpace (writer.c)

// a configuração do mundo (LoadWorldConfig e o .tibia)

func (g NetGame) WorldLimits() (maxPlayers, premiumBuffer, maxNewbies, premiumNewbies int32) {
	w := g.r.Lifecycle.World
	return w.MaxPlayers, w.PremiumPlayerBuffer, w.MaxNewbies, w.PremiumNewbieBuffer
}
func (g NetGame) GameAddress() (addr string, port int32) {
	w := g.r.Lifecycle.World
	return fmt.Sprintf("%d.%d.%d.%d", w.IP[0], w.IP[1], w.IP[2], w.IP[3]), w.Port
}
func (g NetGame) PrivateWorld() bool { return g.r.Config.PrivateWorld }

// o pool dos personagens (crplayer.c)

// poolSlot é o TPlayerData* como o login o vê (communication.Slot).
type poolSlot struct{ d *player.Data }

func (s poolSlot) Locked() int32                  { return s.d.Locked }
func (s poolSlot) CharacterID() uint32            { return s.d.CharacterID }
func (s poolSlot) AccountID() uint32              { return s.d.AccountID }
func (s poolSlot) Profession() int32              { return s.d.Profession }
func (s poolSlot) Rights() [player.NumRights]byte { return s.d.Rights }
func (s poolSlot) NumBuddies() int32              { return int32(len(s.d.Buddies)) }
func (s poolSlot) Fill(sex int32, account uint32, name string, rights [player.NumRights]byte, guild, rank, title string) {
	s.d.Sex, s.d.AccountID, s.d.Name, s.d.Rights = sex, account, name, rights
	s.d.Guild, s.d.Rank, s.d.Title = guild, rank, title
}
func (s poolSlot) SetBuddies(ids []uint32, names []string) {
	s.d.Buddies = s.d.Buddies[:0]
	for i, id := range ids {
		s.d.Buddies = append(s.d.Buddies, player.Buddy{ID: id, Name: names[i]})
	}
}

func dataOf(slot any) *player.Data {
	if s, ok := slot.(poolSlot); ok {
		return s.d
	}
	return nil
}

func (g NetGame) AssignPlayerPoolSlot(id uint32, dontWait bool) any { // origin: AssignPlayerPoolSlot (crplayer.c)
	if d := g.r.PlayerPool.Assign(id, dontWait); d != nil {
		return poolSlot{d}
	}
	return nil
}
func (g NetGame) IncreasePlayerPoolSlotSticky(slot any) { g.r.PlayerPool.IncreaseSticky(dataOf(slot)) } // origin: IncreasePlayerPoolSlotSticky (crplayer.c)
func (g NetGame) DecreasePlayerPoolSlotSticky(slot any) { g.r.PlayerPool.DecreaseSticky(dataOf(slot)) } // origin: DecreasePlayerPoolSlotSticky (crplayer.c)
func (g NetGame) DecreasePlayerPoolSlotStickyOf(id uint32) {
	g.r.PlayerPool.DecreaseStickyID(id) // origin: DecreasePlayerPoolSlotSticky(unsigned long) (crplayer.c)
}
func (g NetGame) ReleasePlayerPoolSlot(slot any) { g.r.PlayerPool.Release(dataOf(slot)) } // origin: ReleasePlayerPoolSlot (crplayer.c)

// IsPlayerOnline é o IsPlayerOnline (crplayer.c): o nome na lista, sem
// diferença de maiúsculas.
func (g NetGame) IsPlayerOnline(name string) bool {
	for _, p := range g.r.PlayerList {
		if p != nil && text.CompareFold(p.Name, name, -1) == 0 {
			return true
		}
	}
	return false
}

// o personagem e as criaturas

func (g NetGame) PlayerExists(id uint32) bool { return g.r.playerByID(id) != nil } // origin: GetPlayer (crplayer.c)

// PlayerState é o GetPlayer(id) com o que o login olha: se está morrendo,
// se está saindo, o nome e a conexão.
func (g NetGame) PlayerState(id uint32) (ok, dying, loggingOut bool, name string, conn encode.Sink) {
	p := g.r.playerByID(id)
	if p == nil {
		return false, false, false, "", nil
	}
	return true, p.IsDead, p.LoggingOut, p.Name, g.r.connOf(p)
}
func (g NetGame) PlayerPosition(id uint32) (x, y, z int32, ok bool) {
	if p := g.r.playerByID(id); p != nil {
		return p.Position.X, p.Position.Y, p.Position.Z, true
	}
	return 0, 0, 0, false
}
func (g NetGame) CreatureExists(id uint32) bool { return g.r.Registry.Get(id) != nil } // origin: GetCreature (crmain.c)
func (g NetGame) KnowingHead(id uint32) *kernel.KnownCreature { // TCreature::FirstKnowingConnection
	if c := g.r.Registry.Get(id); c != nil {
		return c.FirstKnowingConnection
	}
	return nil
}
func (g NetGame) SetKnowingHead(id uint32, k *kernel.KnownCreature) {
	if c := g.r.Registry.Get(id); c != nil {
		c.FirstKnowingConnection = k
	}
}
func (g NetGame) CreaturePosition(id uint32) (x, y, z int32) {
	if c := g.r.Registry.Get(id); c != nil {
		return c.Position.X, c.Position.Y, c.Position.Z
	}
	return 0, 0, 0
}
func (g NetGame) ClearConnection(id uint32)               { g.r.ClearConnection(id) }
func (g NetGame) StartLogout(id uint32, force, flag bool) { g.r.StartLogout(id, force, flag) }
func (g NetGame) LogoutPossible(id uint32) int32 { // origin: TCreature::LogoutPossible (crmain.c)
	if c := g.r.Registry.Get(id); c != nil {
		return g.r.cwLogoutPossible(c)
	}
	return 0
}
func (g NetGame) DecrementIsOnlineOrder(id uint32) { g.r.Writer.Queues.DecrementIsOnlineOrder(id) } // origin: DecrementIsOnlineOrder (writer.c)

// TakeOver é o TPlayer::TakeOver com a conexão nova.
func (g NetGame) TakeOver(id uint32, conn encode.Sink) {
	p := g.r.playerByID(id)
	if p == nil {
		return
	}
	if conn != nil {
		g.r.conns[p] = conn
	}
	p.TakeOver() // origin: TPlayer::TakeOver (crplayer.c)
}
func (g NetGame) NewPlayer(conn encode.Sink, id uint32) (string, bool) {
	return g.r.NewPlayer(conn, id)
}

// o cliente e os comandos

func (g NetGame) SendPing(conn encode.Sink) { encode.SendPing(conn) } // origin: SendPing (sending.c)
func (g NetGame) SendMessage(conn encode.Sink, mode int32, text string) { // origin: SendMessage (sending.c)
	g.r.encoder().SendMessage(conn, mode, text)
}
func (g NetGame) Commands() decode.Commands { return g.r.Commands() }
