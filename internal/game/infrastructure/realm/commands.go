package realm

import (
	"github.com/brunoofgod/go-tibia772/internal/game/application/itemaction"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/decode"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/encode"
)

// Os comandos do cliente (receiving.c) no realm (R7b): o decode.Commands
// com os seis Env ligados ao jogo. O despacho dos pacotes (ReceiveData, o
// DispatchEnv) é da rede (R8); aqui, cada comando é chamado com a conexão
// e o pacote já lido.

// Commands é o leitor de comandos do cliente sobre o realm.
func (r *Realm) Commands() decode.Commands {
	e := cmdEnv{r}
	return decode.Commands{Env: e, Chat: e, Objects: e, Use: e, Player: e, Report: e}
}

// errOf é o RESULT lançado como o erro do decode (nil: NOERROR).
func errOf(res result.Result) error {
	if res == result.NoError {
		return nil
	}
	return res
}

// a conexão (TConnection)

func (e cmdEnv) State(c decode.Conn) int32 { return e.r.Net.State(sinkOf(c)) } // origin: TConnection::State (connections.c)
func (e cmdEnv) Player(c decode.Conn) *creature.Creature { // origin: TConnection::GetPlayer (connections.c)
	if s := sinkOf(c); s != nil {
		return sessionEnv(e).Player(s)
	}
	return nil
}
func (e cmdEnv) Position(c decode.Conn) (x, y, z int32) { return e.r.cwConnectionPosition(c) } // origin: TConnection::GetPosition (connections.c)
func (e cmdEnv) IsVisible(c decode.Conn, x, y, z int32) bool { // origin: TConnection::IsVisible (connections.c)
	return opConns(e).IsVisible(c, x, y, z)
}
func (e cmdEnv) ViewOrigin(c decode.Conn) (dx, dy int32) { // a metade da janela de visão
	if v := viewOf(c); v != nil {
		return v.ViewOrigin()
	}
	return 0, 0
}
func (e cmdEnv) Connections() []decode.Conn { // origin: GetFirstConnection/GetNextConnection (connections.c)
	var cs []decode.Conn
	for _, s := range e.r.Net.Connections() {
		cs = append(cs, s)
	}
	return cs
}
func (e cmdEnv) PlayerConnection(p *creature.Creature) decode.Conn { // origin: TPlayer::Connection (crplayer.c)
	if s := e.r.conn(p); s != nil {
		return s
	}
	return nil
}
func (e cmdEnv) Logout(c decode.Conn, delay int32, flag bool) { e.r.Net.Logout(sinkOf(c), delay, flag) } // origin: TConnection::Logout (connections.c)
func (e cmdEnv) ConnName(c decode.Conn) string                { return e.r.Net.Name(sinkOf(c)) }         // origin: TConnection::GetName (connections.c)
func (e cmdEnv) Terminal(c decode.Conn) (typ, version int32) { // TConnection::TerminalType e TerminalVersion
	return e.r.Net.Terminal(sinkOf(c))
}

// CTime é o ctime(time(NULL)) na hora do realm.
func (e cmdEnv) CTime() string {
	return e.r.now().In(e.r.location()).Format("Mon Jan _2 15:04:05 2006") + "\n"
}

// o mapa e os objetos

func (e cmdEnv) IsOnMap(x, y, z int32) bool                  { return e.r.Store.IsOnMap(x, y, z) } // origin: IsOnMap (map.c)
func (e cmdEnv) ObjectTypeExists(t int32) bool               { return e.r.Catalog.Exists(t) }      // origin: ObjectTypeExists (objects.c)
func (e cmdEnv) ObjectType(t int32) item.ObjectType          { return e.r.Catalog.Type(t) }
func (e cmdEnv) ObjectExists(obj world.Object) bool          { return e.r.Store.Exists(obj) }
func (e cmdEnv) TypeOf(obj world.Object) item.ObjectType     { return e.r.Store.Type(obj) }
func (e cmdEnv) TypeID(obj world.Object) int32               { return e.r.Store.Type(obj).ID() }
func (e cmdEnv) HasFlag(t item.ObjectType, f item.Flag) bool { return t.HasFlag(f) }
func (e cmdEnv) TypeAttribute(t item.ObjectType, a item.TypeAttribute) uint32 {
	return t.Attribute(a)
}

// looker é o Look (operate.c) com as casas e a descrição das runas.
func (r *Realm) looker() *itemaction.Looker {
	return &itemaction.Looker{Op: r.operator(), Houses: houseNames{r}, CheckRight: r.checkRight,
		MagicItemDescription: func(obj world.Object) (string, int32) {
			return r.Magic.MagicItemDescription(obj, magicEnv{r}) // origin: GetMagicItemDescription (magic.c)
		}}
}

// houseNames são as casas como o Look as lê.
type houseNames struct{ r *Realm }

func (h houseNames) HouseID(x, y, z int32) uint16       { return h.r.Store.HouseID(x, y, z) }
func (h houseNames) Name(id uint16) (string, bool)      { return h.r.Houses.Name(id) }      // origin: GetHouseName (houses.c)
func (h houseNames) OwnerName(id uint16) (string, bool) { return h.r.Houses.OwnerName(id) } // origin: GetHouseOwner (houses.c)
func (e cmdEnv) Look(id uint32, obj world.Object) error { return errOf(e.r.looker().Look(id, obj)) }
func (e cmdEnv) EditText(id uint32, obj world.Object, text string) error { // origin: EditText (operate.c)
	return errOf(e.r.operator().EditText(id, obj, text))
}

// a fila de ações (cract.c)

func (e cmdEnv) ToDoClear(p *creature.Creature) (bool, error) {
	return e.r.Registry.ToDoClear(p, todoEnv(e)), nil // origin: TCreature::ToDoClear (cract.c)
}
func (e cmdEnv) ToDoAdd(p *creature.Creature, t creature.ToDoEntry) error {
	e.r.Registry.ToDoAdd(p, t, todoEnv(e)) // origin: TCreature::ToDoAdd (cract.c)
	return nil
}
func (e cmdEnv) ToDoStart(p *creature.Creature) error {
	e.r.Registry.ToDoStart(p, todoEnv(e)) // origin: TCreature::ToDoStart (cract.c)
	return nil
}
func (e cmdEnv) ToDoYield(p *creature.Creature) { e.r.Registry.ToDoYield(p, todoEnv(e)) } // origin: TCreature::ToDoYield (cract.c)
func (e cmdEnv) ToDoStop(p *creature.Creature)  { e.r.Registry.ToDoStop(p, todoEnv(e)) }  // origin: TCreature::ToDoStop (cract.c)
func (e cmdEnv) ToDoWait(p *creature.Creature, ms int32) { // origin: TCreature::ToDoWait (cract.c)
	e.r.Registry.ToDoWait(p, ms, todoEnv(e))
}
func (e cmdEnv) ToDoRotate(p *creature.Creature, d int32) error { // origin: TCreature::ToDoRotate (cract.c)
	return errOf(e.r.Registry.ToDoRotate(p, d, todoEnv(e)))
}

// ToDoTalk: o destinatário vai sempre como texto (o buffer do CTalk nunca
// é NULL; vazio nas falas sem destinatário).
func (e cmdEnv) ToDoTalk(p *creature.Creature, mode int32, addressee, text string, check bool) error {
	e.r.Registry.ToDoTalk(p, mode, &addressee, &text, check, todoEnv(e)) // origin: TCreature::ToDoTalk (cract.c)
	return nil
}
func (e cmdEnv) ToDoMove(p *creature.Creature, x, y, z int32, t item.ObjectType, rnum uint8, dx, dy, dz int32, count uint8) error {
	return errOf(e.r.Registry.ToDoMove(p, x, y, z, t, rnum, dx, dy, dz, count, execEnv(e))) // origin: TCreature::ToDoMove (cract.c)
}
func (e cmdEnv) ToDoTrade(p *creature.Creature, x, y, z int32, t item.ObjectType, rnum uint8, partner uint32) error {
	return errOf(e.r.Registry.ToDoTrade(p, x, y, z, t, rnum, partner, execEnv(e))) // origin: TCreature::ToDoTrade (cract.c)
}
func (e cmdEnv) ToDoUse(p *creature.Creature, count uint8, x, y, z int32, t item.ObjectType, rnum, extra uint8,
	x2, y2, z2 int32, t2 item.ObjectType, rnum2 uint8) error {
	return errOf(e.r.Registry.ToDoUse(p, count, x, y, z, t, rnum, extra, x2, y2, z2, t2, rnum2, execEnv(e))) // origin: TCreature::ToDoUse (cract.c)
}
func (e cmdEnv) ToDoUseObjects(p *creature.Creature, count uint8, obj, obj2 world.Object) error {
	return errOf(e.r.Registry.ToDoUseObjects(p, count, obj, obj2, execEnv(e))) // origin: TCreature::ToDoUse (cract.c)
}
func (e cmdEnv) ToDoTurn(p *creature.Creature, x, y, z int32, t item.ObjectType, rnum uint8) error {
	return errOf(e.r.Registry.ToDoTurn(p, x, y, z, t, rnum, execEnv(e))) // origin: TCreature::ToDoTurn (cract.c)
}
func (e cmdEnv) ToDoAttack(p *creature.Creature) error { // origin: TCreature::ToDoAttack (cract.c)
	return errOf(e.r.Registry.ToDoAttack(p, execEnv(e)))
}

// o combate (crcombat.c)

func (e cmdEnv) SetAttackMode(p *creature.Creature, mode uint8) { // origin: TCombat::SetAttackMode (crcombat.c)
	e.r.Registry.SetAttackMode(p, mode, combatEnv(e))
}
func (e cmdEnv) SetChaseMode(p *creature.Creature, mode uint8) { e.r.Registry.SetChaseMode(p, mode) } // origin: TCombat::SetChaseMode (crcombat.c)
func (e cmdEnv) SetSecureMode(p *creature.Creature, mode uint8) { // origin: TCombat::SetSecureMode (crcombat.c)
	e.r.Registry.SetSecureMode(p, mode)
}

// SetAttackDest: o CAttack não olha o RESULT (o erro já foi ao cliente).
func (e cmdEnv) SetAttackDest(p *creature.Creature, id uint32, follow bool) { // origin: TCombat::SetAttackDest (crcombat.c)
	e.r.Registry.SetAttackDest(p, id, follow, execEnv(e))
}

// o jogador (TPlayer)

func (e cmdEnv) Level(p *creature.Creature) int32 { return p.Skills.Skills[0].Get() } // origin: TSkill::Get (crskill.c)
func (e cmdEnv) CreatureName(id uint32) (string, bool) { // GetCreature(id)->Name
	if c := e.r.Registry.Get(id); c != nil {
		return c.Name, true
	}
	return "", false
}
func (e cmdEnv) PlayerByID(id uint32) *creature.Creature { return e.r.cwGetPlayer(id) }                   // origin: GetPlayer(unsigned long) (crplayer.c)
func (r *Realm) cwCharacterID(name string) uint32        { return r.Players.Index.CharacterID(name) }     // origin: GetCharacterID (crplayer.c)
func (e cmdEnv) CharacterName(name string) string        { return e.r.Players.Index.CharacterName(name) } // origin: GetCharacterName (crplayer.c)
func (e cmdEnv) PlayerIP(p *creature.Creature) string    { return e.r.playerOf(p).IPAddress }             // origin: TPlayer::IPAddress (crplayer.c)
func (e cmdEnv) Request(p *creature.Creature) (text, gamemaster uint32) {
	pl := e.r.playerOf(p)
	return pl.Request, pl.RequestProcessingGamemaster
}
func (e cmdEnv) SetRequest(p *creature.Creature, text, timestamp, gamemaster uint32) {
	pl := e.r.playerOf(p)
	pl.Request, pl.RequestTimestamp, pl.RequestProcessingGamemaster = text, timestamp, gamemaster
}
func (e cmdEnv) SetRequestGamemaster(p *creature.Creature, gm uint32) {
	e.r.playerOf(p).RequestProcessingGamemaster = gm
}
func (e cmdEnv) ClearRequest(p *creature.Creature)     { e.r.playerOf(p).Request = 0 }
func (e cmdEnv) AddTutorActivity(p *creature.Creature) { e.r.playerOf(p).TutorActivities++ }
func (e cmdEnv) InspectTrade(p *creature.Creature, own bool, pos int32) world.Object {
	return e.r.playerOf(p).InspectTrade(own, pos) // origin: TPlayer::InspectTrade (crplayer.c)
}
func (e cmdEnv) AcceptTrade(p *creature.Creature) { e.r.playerOf(p).AcceptTrade() } // origin: TPlayer::AcceptTrade (crplayer.c)
func (e cmdEnv) AddBuddy(p *creature.Creature, name string) { // origin: TPlayer::AddBuddy (crplayer.c)
	e.r.playerOf(p).AddBuddy(name, false)
}
func (e cmdEnv) RemoveBuddy(p *creature.Creature, id uint32) { e.r.playerOf(p).RemoveBuddy(id) } // origin: TPlayer::RemoveBuddy (crplayer.c)
func (e cmdEnv) OutfitIsOriginal(p *creature.Creature) bool  { return p.Outfit == p.OrgOutfit }
func (e cmdEnv) SetOutfit(p *creature.Creature, id uint16, colors [4]byte) {
	p.Outfit = creature.Outfit{ID: int32(id), Colors: colors}
}
func (e cmdEnv) SetOriginalOutfit(p *creature.Creature, id uint16, colors [4]byte) {
	p.OrgOutfit = creature.Outfit{ID: int32(id), Colors: colors}
}
func (e cmdEnv) PartyLeader(p *creature.Creature) uint32 { return e.r.cwPartyLeader(p, false) } // origin: TPlayer::GetPartyLeader (crplayer.c)

// a party (operate.c)

func (e cmdEnv) InviteToParty(id, guest uint32)    { e.r.parties().Invite(id, guest) }          // origin: InviteToParty (operate.c)
func (e cmdEnv) JoinParty(id, host uint32)         { e.r.parties().Join(id, host) }             // origin: JoinParty (operate.c)
func (e cmdEnv) RevokeInvitation(id, guest uint32) { e.r.parties().Revoke(id, guest) }          // origin: RevokeInvitation (operate.c)
func (e cmdEnv) PassLeadership(id, member uint32)  { e.r.parties().PassLeadership(id, member) } // origin: PassLeadership (operate.c)
func (e cmdEnv) LeaveParty(id uint32, forced bool) { e.r.parties().Leave(id, forced) }          // origin: LeaveParty (operate.c)

// os canais (operate.c)

func (e cmdEnv) NumberOfChannels() int32 { return e.r.channels().Number() } // origin: GetNumberOfChannels (operate.c)
func (r *Realm) cwChannelSubscribed(ch int32, id uint32) bool { // origin: ChannelSubscribed (operate.c)
	return r.channels().Subscribed(ch, id)
}
func (e cmdEnv) ChannelAvailable(ch int32, id uint32) bool     { return e.r.channels().Available(ch, id) } // origin: ChannelAvailable (operate.c)
func (e cmdEnv) JoinChannel(ch int32, id uint32) (bool, error) { return e.r.channels().Join(ch, id) }      // origin: JoinChannel (operate.c)
func (e cmdEnv) LeaveChannel(ch int32, id uint32, close bool) { // origin: LeaveChannel (operate.c)
	e.r.channels().Leave(ch, id, close)
}
func (e cmdEnv) OpenChannel(id uint32) error { return e.r.channels().Open(id) } // origin: OpenChannel (operate.c)
func (e cmdEnv) InviteToChannel(id uint32, name string) error { // origin: InviteToChannel (operate.c)
	return e.r.channels().Invite(id, name)
}
func (e cmdEnv) ExcludeFromChannel(id uint32, name string) error { // origin: ExcludeFromChannel (operate.c)
	return e.r.channels().Exclude(id, name)
}
func (e cmdEnv) DeleteGamemasterRequest(name string) { playerEnv(e).DeleteGamemasterRequest(name) }

// o que vai ao cliente (sending.c)

func (e cmdEnv) SendSnapback(c decode.Conn) { // origin: SendSnapback (sending.c)
	if s := sinkOf(c); s != nil {
		encode.SendSnapback(s, sessionEnv(e))
	}
}
func (e cmdEnv) SendResult(c decode.Conn, res result.Result) { // origin: SendResult (sending.c)
	if s := sinkOf(c); s != nil {
		e.r.encoder().SendResult(s, int32(res), sessionEnv(e))
	}
}
func (e cmdEnv) SendFieldData(c decode.Conn, x, y, z int32) { // origin: SendFieldData (sending.c)
	if v := viewOf(c); v != nil {
		e.r.encoder().SendFieldData(v, x, y, z, mapEnv(e))
	}
}
func (e cmdEnv) SendMessage(c decode.Conn, mode int32, text string) { // origin: SendMessage (sending.c)
	if s := sinkOf(c); s != nil {
		e.r.encoder().SendMessage(s, mode, text)
	}
}
func (e cmdEnv) SendTalk(c decode.Conn, statement uint32, sender string, mode int32, text string, data int32) {
	if s := sinkOf(c); s != nil {
		e.r.encoder().SendTalk(s, statement, sender, mode, text, data) // origin: SendTalk (sending.c)
	}
}
func (e cmdEnv) SendContainer(c decode.Conn, w int32)      { opSender(e).SendContainer(c, w) }
func (e cmdEnv) SendCloseContainer(c decode.Conn, w int32) { opSender(e).SendCloseContainer(c, w) }
func (e cmdEnv) SendOutfit(c decode.Conn) { // origin: SendOutfit (sending.c)
	if p := e.r.playerOfSink(sinkOf(c)); p != nil {
		playerEnv(e).SendOutfit(p)
	}
}
func (e cmdEnv) SendChannels(c decode.Conn) { // origin: SendChannels (sending.c)
	if s := sinkOf(c); s != nil {
		e.r.encoder().SendChannels(s, sendEnv(e))
	}
}
func (e cmdEnv) SendOpenChannel(c decode.Conn, ch int32) { // origin: SendOpenChannel (sending.c)
	if s := sinkOf(c); s != nil {
		e.r.encoder().SendOpenChannel(s, ch, sendEnv(e))
	}
}
func (e cmdEnv) SendOpenOwnChannel(c decode.Conn, ch int32) { chatSender(e).SendOpenOwnChannel(c, ch) }
func (e chatSender) SendOpenOwnChannel(c any, ch int32) { // origin: SendOpenOwnChannel (sending.c)
	if s := sinkOf(c); s != nil {
		e.r.encoder().SendOpenOwnChannel(s, ch, sendEnv(e))
	}
}
func (e cmdEnv) SendOpenRequestQueue(c decode.Conn) { // origin: SendOpenRequestQueue (sending.c)
	if s := sinkOf(c); s != nil {
		encode.SendOpenRequestQueue(s)
	}
}
func (e cmdEnv) SendPrivateChannel(c decode.Conn, name string) { // origin: SendPrivateChannel (sending.c)
	if s := sinkOf(c); s != nil {
		encode.SendPrivateChannel(s, name)
	}
}
func (e cmdEnv) SendFinishRequest(c decode.Conn, name string) { // origin: SendFinishRequest (sending.c)
	if s := sinkOf(c); s != nil {
		encode.SendFinishRequest(s, name)
	}
}
func (e cmdEnv) SendCloseRequest(c decode.Conn) { listSender(e).SendCloseRequest(c) }
func (e listSender) SendCloseRequest(c any) { // origin: SendCloseRequest (sending.c)
	if s := sinkOf(c); s != nil {
		encode.SendCloseRequest(s)
	}
}
func (e cmdEnv) SendExistingRequests(c decode.Conn) { // origin: SendExistingRequests (sending.c)
	e.r.syncOnline().SendExistingRequests(c, e.r.Round, dynStrings(e), listSender(e))
}

// dynStrings é a tabela das strings dinâmicas como a lista a lê.
type dynStrings struct{ r *Realm }

func (d dynStrings) GetDynamicString(n uint32) string { s, _ := d.r.cwDynamicString(n); return s } // origin: GetDynamicString (strings.c)

func (r *Realm) cwCheckBanishmentRight(id uint32, reason, action int32) bool { // origin: CheckBanishmentRight (info.c)
	return r.info().CheckBanishmentRight(id, reason, action)
}
