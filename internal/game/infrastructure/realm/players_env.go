package realm

import (
	"time"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/house"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/encode"
)

// playerEnv: o lado de fora do TPlayer no login e no logout (R7a).

// playerRightsOf é o GetPlayer(id) do CheckRight (info.c): os direitos do
// jogador, ou nil.
func (r *Realm) playerRightsOf(id uint32) *[objectinfo.NumRightBytes]byte {
	if p := r.playerByID(id); p != nil {
		return &p.Rights
	}
	return nil
}

// checkRight é o CheckRight(id, right) (info.c).
func (r *Realm) checkRight(id uint32, right int32) bool { return r.info().CheckRight(id, right) }

func (e playerRights) CheckRight(id uint32, right player.Right) bool {
	return e.r.checkRight(id, int32(right))
} // origin: CheckRight (info.c)

func (e playerEnv) Round() uint32        { return e.r.Round }
func (e playerEnv) Milliseconds() uint32 { return e.r.Milliseconds }
func (e playerEnv) Now() int64           { return e.r.now().Unix() }
func (e playerEnv) WorldType() int32     { return e.r.WorldType }
func (e playerEnv) CheckRight(id uint32, right player.Right) bool {
	return e.r.checkRight(id, int32(right))
}                                                 // origin: CheckRight (info.c)
func (e playerEnv) Store() *world.Store           { return e.r.Store }
func (e playerEnv) Objects() *objectinfo.Info     { i := e.r.info(); return &i }
func (e playerEnv) Pool() *player.Pool            { return e.r.PlayerPool }
func (e playerEnv) Index() *player.Index          { return e.r.Players.Index }
func (e playerEnv) Races() skill.Races            { return e.r.Races }
func (e playerEnv) PlayerList() *[]*player.Player { return &e.r.PlayerList }
func (e playerEnv) PlayerMutex() player.Locker    { return e.r.Players.List.Mutex }
func (e playerEnv) Players() []*player.Player     { return e.r.PlayerList }
func (e playerEnv) LocalTime(t int64) time.Time   { return time.Unix(t, 0).In(e.r.location()) } // localtime

// FindPlayer é o GetPlayer(id) do TPlayer: o jogador, e se há criatura.
func (e playerEnv) FindPlayer(id uint32) (*player.Player, bool) { // origin: GetPlayer(unsigned long) (crplayer.c)
	c := e.r.Registry.Get(id)
	if c == nil {
		return nil, false
	}
	return e.r.playerOf(c), true
}

func (e playerEnv) SetID(p *player.Player, id uint32) { e.r.Registry.SetID(&p.Creature, id) }   // origin: TCreature::SetID (crmain.c)
func (e playerEnv) SetInCrList(p *player.Player)      { e.r.Registry.SetInCrList(&p.Creature) } // origin: TCreature::SetInCrList (crmain.c)

// SetOnMap: o TCreature::SetOnMap registra o erro e devolve falso; o
// construtor do TPlayer guarda o ERROR.
func (e playerEnv) SetOnMap(p *player.Player) result.Result { // origin: TCreature::SetOnMap (cract.c)
	if !e.r.Registry.SetOnMap(&p.Creature, notifyEnv(e)) {
		return result.Error
	}
	return result.NoError
}

func (e playerEnv) IncrementPlayersOnline() { e.r.SHM.IncrementPlayersOnline() } // origin: IncrementPlayersOnline (shm.c)
func (e playerEnv) DecrementPlayersOnline() { e.r.SHM.DecrementPlayersOnline() } // origin: DecrementPlayersOnline (shm.c)
func (e playerEnv) IncrementNewbiesOnline() { e.r.SHM.IncrementNewbiesOnline() } // origin: IncrementNewbiesOnline (shm.c)
func (e playerEnv) DecrementNewbiesOnline() { e.r.SHM.DecrementNewbiesOnline() } // origin: DecrementNewbiesOnline (shm.c)

func (e playerEnv) NotifyBuddies(id uint32, name string, online bool) { // origin: NotifyBuddies (crplayer.c)
	e.r.syncOnline().NotifyBuddies(id, name, online, playerRights(e), listSender(e))
}

func (e playerEnv) StartPosition(newbie bool) world.Point     { return e.r.Store.StartPosition(newbie) } // origin: GetStartPosition (map.c)
func (e playerEnv) ExitPosition(h uint16) (world.Point, bool) { return e.r.Houses.ExitPosition(h) }      // origin: GetExitPosition (houses.c)
func (e playerEnv) IsInvited(h uint16, p *player.Player, since int32) bool { // origin: IsInvited (houses.c)
	return e.r.Houses.IsInvited(h, &house.Visitor{ID: p.ID, Name: p.Name, Guild: p.Guild, Rank: p.Rank,
		Premium: e.r.checkRight(p.ID, int32(player.RightPremiumAccount))}, since)
}

func (e playerEnv) SendMails(d *player.Data) { e.r.MoveUse.SendMails(d, mailEnv(e)) } // origin: SendMails (moveuse.c)

func (e playerEnv) GraphicalEffect(obj world.Object, effect int32) { // origin: GraphicalEffect(Object, int) (operate.c)
	e.r.operator().GraphicalEffect(obj, effect)
}
func (e playerEnv) GraphicalEffectAt(p world.Point, effect int32) { // origin: GraphicalEffect(int, int, int, int) (operate.c)
	e.r.operator().GraphicalEffectAt(p.X, p.Y, p.Z, effect)
}
func (e playerEnv) AnnounceChanged(id uint32, kind int) { // origin: AnnounceChangedCreature (operate.c)
	e.r.operator().AnnounceChangedCreature(id, int32(kind))
}
func (e playerEnv) NotifyChangeInventory(p *player.Player) { // origin: TCreature::NotifyChangeInventory (cract.c)
	e.r.Registry.NotifyChangeInventory(&p.Creature, notifyEnv(e))
}
func (e playerEnv) CheckCombatValues(p *player.Player) { // origin: TCombat::CheckCombatValues (crcombat.c)
	e.r.Registry.CheckCombatValues(&p.Creature, combatEnv(e))
}

// IPAddress e EnterGame são da conexão (connections.c): vão para a rede.
func (e playerEnv) IPAddress(p *player.Player) string { return e.r.Net.IPAddress(e.r.connOf(p)) } // origin: TConnection::GetIPAddress (connections.c)
func (e playerEnv) EnterGame(p *player.Player)        { e.r.Net.EnterGame(e.r.connOf(p)) }        // origin: TConnection::EnterGame (connections.c)

// o que vai ao cliente (sending.c), pela conexão do jogador
func (e playerEnv) SendInitGame(p *player.Player) { // origin: SendInitGame (sending.c)
	if s := e.r.connOf(p); s != nil {
		encode.SendInitGame(s, p.ID, sessionEnv(e))
	}
}
func (e playerEnv) SendRights(p *player.Player) { // origin: SendRights (sending.c)
	if s := e.r.connOf(p); s != nil {
		encode.SendRights(s, sessionEnv(e))
	}
}
func (e playerEnv) SendAmbiente(p *player.Player) { // origin: SendAmbiente (sending.c)
	if s := e.r.connOf(p); s != nil {
		encode.SendAmbiente(s, sessionEnv(e))
	}
}
func (e playerEnv) SendOutfit(p *player.Player) { // origin: SendOutfit (sending.c)
	if s := e.r.connOf(p); s != nil {
		encode.SendOutfit(s, sessionEnv(e))
	}
}
func (e playerEnv) SendFullScreen(p *player.Player) { // origin: SendFullScreen (sending.c)
	if v, ok := e.r.connOf(p).(encode.Viewer); ok {
		e.r.encoder().SendFullScreen(v, mapEnv(e))
	}
}
func (e playerEnv) SendBodyInventory(p *player.Player) { // origin: SendBodyInventory (sending.c)
	if v, ok := e.r.connOf(p).(encode.Viewer); ok {
		e.r.encoder().SendBodyInventory(v, p.ID, mapEnv(e))
	}
}
func (e playerEnv) SendPlayerData(p *player.Player) { // origin: SendPlayerData (sending.c)
	if s := e.r.connOf(p); s != nil {
		e.r.encoder().SendPlayerData(s, sendEnv(e))
	}
}
func (e playerEnv) SendPlayerSkills(p *player.Player) { // origin: SendPlayerSkills (sending.c)
	if s := e.r.connOf(p); s != nil {
		e.r.encoder().SendPlayerSkills(s, sendEnv(e))
	}
}
func (e playerEnv) SendMessage(p *player.Player, mode int, text string) { // origin: SendMessage (sending.c)
	if s := e.r.connOf(p); s != nil {
		e.r.encoder().SendMessage(s, int32(mode), text)
	}
}
func (e playerEnv) SendPlayerState(p *player.Player, state uint8) { // origin: SendPlayerState (sending.c)
	if s := e.r.connOf(p); s != nil {
		encode.SendPlayerState(s, state)
	}
}

// os adaptadores do sending.c
type (
	// mapEnv é o mapa e os objetos como o cliente os vê (encode.ItemEnv).
	mapEnv struct{ r *Realm }
	// sendEnv são os dados do jogador para o cliente (encode.PlayerEnv).
	sendEnv struct{ r *Realm }
	// listSender é o que a lista de jogadores manda (player.Sender).
	listSender struct{ r *Realm }
)

func (e sessionEnv) Player(s encode.Sink) *creature.Creature { // origin: TConnection::GetPlayer (connections.c)
	if p := e.r.playerOfSink(s); p != nil {
		return &p.Creature
	}
	return nil
}
func (e sessionEnv) CheckRight(id uint32, right int32) bool { return e.r.checkRight(id, right) } // origin: CheckRight (info.c)

func (e sendEnv) Player(s encode.Sink) *creature.Creature { return sessionEnv(e).Player(s) }
func (e sendEnv) CheckRight(id uint32, right int32) bool  { return e.r.checkRight(id, right) }

func (e mapEnv) Error(text string)                      { e.r.Log.Error(text) }
func (e mapEnv) Exists(obj world.Object) bool           { return e.r.Store.Exists(obj) }
func (e mapEnv) Type(obj world.Object) item.ObjectType  { return e.r.Store.Type(obj) }
func (e mapEnv) FirstObject(x, y, z int32) world.Object { return e.r.Store.FirstObject(x, y, z) }
func (e mapEnv) Next(obj world.Object) world.Object     { return e.r.Store.Next(obj) }
func (e mapEnv) CreatureByObject(obj world.Object) *creature.Creature {
	return e.r.Registry.GetByObject(obj)
}
func (e mapEnv) CreatureByID(id uint32) *creature.Creature     { return e.r.Registry.Get(id) }
func (e mapEnv) BodyObject(id uint32, pos int32) world.Object  { return e.r.info().BodyObject(id, pos) } // origin: GetBodyObject (info.c)
func (e mapEnv) ConnPlayer(v encode.Viewer) *creature.Creature { return sessionEnv(e).Player(v) }
func (e mapEnv) PlayerByID(id uint32) *creature.Creature { // origin: GetPlayer(unsigned long) (crplayer.c)
	if p := e.r.playerByID(id); p != nil {
		return &p.Creature
	}
	return nil
}
