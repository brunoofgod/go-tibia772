package realm

import (
	"github.com/brunoofgod/go-tibia772/internal/game/application/chat"
	"github.com/brunoofgod/go-tibia772/internal/game/application/party"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/npc"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/encode"
)

// Os adaptadores dos jogadores ligados à medida que o teste da R7a os
// pede (o login, a vez, o combate e o logout).

// mailEnv: as cartas guardadas no login (moveuse.MailEnv)

func (e mailEnv) Thread() int32                  { return e.r.GamePid } // a thread que trava o slot
func (e mailEnv) Error(text string)              { e.r.Log.Error(text) }
func (e mailEnv) Print(level int32, text string) { e.r.Log.Print(level, text) }

// channels são os canais (operate.c), criados no primeiro uso.
func (r *Realm) channels() *chat.Channels {
	if r.chans == nil {
		r.chans = &chat.Channels{Channels: chat.NewChannels(), Player: r.playerByID,
			Conn:       func(p *player.Player) any { return r.connOf(p) },
			CheckRight: r.checkRight, Identify: r.chatIdentify,
			CharacterID:   func(name string) uint32 { return r.cwCharacterID(name) },               // GetCharacterID (crplayer.c)
			CharacterName: func(name string) string { return r.Players.Index.CharacterName(name) }, // GetCharacterName (crplayer.c)
			Send:          chatSender{r}, Log: r.Log}
	}
	return r.chans
}

// chatIdentify é o IdentifyPlayer (crplayer.c) dos canais e das falas
// privadas. O nome vai por ponteiro, como no original: sem exact, o "~" do
// fim sai dele, e quem chama usa o nome cortado depois (o GetCharacterID
// de InviteToChannel).
func (r *Realm) chatIdentify(name *string, exact, ignoreGM bool) (int, *player.Player) {
	var o *player.Online
	code := r.syncOnline().Identify(name, exact, ignoreGM, &o, playerRights{r})
	if o == nil {
		return code, nil
	}
	return code, r.playerByID(o.ID)
}

// parties são as parties (operate.c), criadas no primeiro uso.
func (r *Realm) parties() *party.Manager {
	if r.party == nil {
		r.party = &party.Manager{Player: r.playerByID, Conn: func(p *player.Player) any { return r.connOf(p) },
			Round: func() uint32 { return r.Round }, Send: partySender{r}, Log: r.Log}
	}
	return r.party
}

type (
	chatSender  struct{ r *Realm }
	partySender struct{ r *Realm }
)

// playerEnv: o destrutor do TPlayer

// LogoutOrder é a ordem da saída (writer.c) com os campos do TPlayer.
func (e playerEnv) LogoutOrder(p *player.Player) {
	e.r.Writer.Queues.LogoutOrder(e.r.orderCreature(&p.Creature))
} // origin: LogoutOrder (writer.c)

func (e playerEnv) DestroyCreature(p *player.Player) { e.r.destroyCreature(&p.Creature) } // origin: TCreature::~TCreature (crmain.c)
func (e playerEnv) LeaveAllChannels(id uint32)       { e.r.channels().LeaveAll(id) }      // origin: LeaveAllChannels (operate.c)
func (e playerEnv) LeaveParty(id uint32)             { e.r.parties().Leave(id, true) }    // origin: LeaveParty (operate.c)
func (e playerEnv) DeleteGamemasterRequest(name string) { // origin: DeleteGamemasterRequest (sending.c)
	e.r.encoder().DeleteGamemasterRequest(&name, sessionEnv(e))
}

// playerEnv: o inventário, a fila e o combate do jogador

func (e playerEnv) Create(con world.Object, t item.ObjectType, value uint32) (world.Object, result.Result) {
	return e.r.operator().Create(con, t, value) // origin: Create (operate.c)
}

// Move é o Move(cr, obj, dest, count, true, ignore) (operate.c).
func (e playerEnv) Move(cr uint32, obj, dest world.Object, count int32, ignore world.Object) result.Result {
	return e.r.operator().Move(cr, obj, dest, count, true, ignore)
}
func (e playerEnv) CheckInventoryPlace(t item.ObjectType, con, ignore world.Object) result.Result {
	return e.r.operator().CheckInventoryPlace(t, con, ignore) // origin: CheckInventoryPlace (operate.c)
}
func (e playerEnv) ToDoClear(p *player.Player) { e.r.Registry.ToDoClear(&p.Creature, todoEnv(e)) } // origin: TCreature::ToDoClear (cract.c)
func (e playerEnv) ToDoWait(p *player.Player, ms int32) { // origin: TCreature::ToDoWait (cract.c)
	e.r.Registry.ToDoWait(&p.Creature, ms, todoEnv(e))
}

// ToDoStart: o TCreature::ToDoStart do port não lança.
func (e playerEnv) ToDoStart(p *player.Player) result.Result { // origin: TCreature::ToDoStart (cract.c)
	e.r.Registry.ToDoStart(&p.Creature, todoEnv(e))
	return result.NoError
}
func (e playerEnv) ToDoAttack(p *player.Player) result.Result { // origin: TCreature::ToDoAttack (cract.c)
	return e.r.Registry.ToDoAttack(&p.Creature, execEnv(e))
}
func (e playerEnv) StopAttack(p *player.Player) {
	e.r.Registry.StopAttack(&p.Creature, 0, combatEnv(e))
} // origin: TCombat::StopAttack (crcombat.c)
func (e playerEnv) BlockLogout(p *player.Player, delay int32, pz bool) {
	e.r.cwBlockLogout(&p.Creature, delay, pz)
}
func (e playerEnv) IsInvitedToParty(guest, host uint32) bool {
	return e.r.parties().IsInvited(guest, host)
} // origin: IsInvitedToParty (operate.c)
func (e playerEnv) SendResult(p *player.Player, res int32) {
	e.r.cwSendResult(&p.Creature, result.Result(res))
}
func (e playerEnv) SendCloseContainer(p *player.Player, w int32) {
	e.r.cwSendCloseContainer(&p.Creature, w)
}
func (e playerEnv) SendCloseTrade(p *player.Player) { e.r.cwSendCloseTrade(&p.Creature) }
func (e playerEnv) SendBuddyData(p *player.Player, id uint32, name string, online bool) { // origin: SendBuddyData (sending.c)
	if s := e.r.connOf(p); s != nil {
		encode.SendBuddyData(s, id, name, online)
	}
}
func (e playerEnv) SendSetInventory(p *player.Player, pos int32, obj world.Object) { // origin: SendSetInventory (sending.c)
	if v := e.r.viewer(&p.Creature); v != nil {
		e.r.encoder().SendSetInventory(v, pos, obj, mapEnv(e))
	}
}
func (e playerEnv) SendCreatureSkull(p *player.Player, id uint32) { // origin: SendCreatureSkull (sending.c)
	if v := e.r.viewer(&p.Creature); v != nil {
		e.r.encoder().SendCreatureSkull(v, id, mapEnv(e))
	}
}
func (e playerEnv) KnownCreature(p *player.Player, id uint32) int32 { // origin: TConnection::KnownCreature (connections.c)
	if v := e.r.viewer(&p.Creature); v != nil {
		return v.KnownCreature(id, false)
	}
	return 0
}

// sendEnv: os dados do jogador e os canais para o cliente

// skillView é o TSkill como o sending.c o lê.
type skillView struct{ s *skill.Skill }

func (v skillView) Get() int32         { return v.s.Get() }
func (v skillView) GetProgress() int32 { return v.s.GetProgress() }
func (v skillView) Max() int32         { return v.s.Max }
func (v skillView) Exp() int32         { return v.s.Exp }

func (e sendEnv) Skill(c *creature.Creature, nr int32) encode.SkillView {
	if s := c.Skills.Skills[nr]; s != nil {
		return skillView{s}
	}
	return nil
}
func (e sendEnv) InventoryWeight(id uint32) int32 { return e.r.info().InventoryWeight(id) } // origin: GetInventoryWeight (info.c)
func (e sendEnv) MayOpenChannel(id uint32) bool   { return e.r.channels().MayOpen(id) }     // origin: MayOpenChannel (operate.c)
func (e sendEnv) NumberOfChannels() int32         { return e.r.channels().Number() }        // origin: GetNumberOfChannels (operate.c)
func (e sendEnv) ChannelAvailable(ch int32, id uint32) bool { // origin: ChannelAvailable (operate.c)
	return e.r.channels().Available(ch, id)
}
func (e sendEnv) ChannelName(ch int32, id uint32) (string, bool) { // origin: GetChannelName (operate.c)
	return e.r.channels().Name(ch, id), true
}

// talker é o Talk (operate.c) sobre os canais, as falas e as conexões.
func (r *Realm) talker() *chat.Talker {
	if r.talk == nil {
		r.talk = &chat.Talker{Channels: r.channels(), Statements: r.communication(), Registry: r.Registry,
			Coordinates: r.Store.Coordinates, PlayerOf: r.playerOf, Send: chatSender{r},
			CheckForSpell: r.checkForSpell,
			Round:         func() uint32 { return r.Round },
			Connections: func() []any {
				var cs []any
				for _, s := range r.Net.Connections() {
					cs = append(cs, s)
				}
				return cs
			},
			ConnState:  func(c any) int32 { return r.Net.State(c.(encode.Sink)) },
			ConnPlayer: func(c any) *player.Player { return r.playerOfSink(c.(encode.Sink)) },
			ConnPosition: func(c any) (x, y, z int32) {
				if v, ok := c.(encode.Viewer); ok {
					return v.Position()
				}
				return 0, 0, 0
			},
			TalkStimulus: r.talkStimulus,
		}
	}
	return r.talk
}

// talkStimulus é o virtual TCreature::TalkStimulus: o do NPC ou o da base.
func (r *Realm) talkStimulus(c *creature.Creature, speaker uint32, text string) {
	if n, ok := r.nonplayerOf(c).(*npc.NPC); ok {
		n.TalkStimulus(speaker, &text, npcVirtEnv{r}) // origin: TNPC::TalkStimulus (crnonpl.c)
		return
	}
	c.TalkStimulus(speaker, text)
}

// cwTalk é o Talk(cr, mode, addressee, text, checkSpamming) (operate.c).
func (r *Realm) cwTalk(cr uint32, mode int32, addressee, text *string, check bool) result.Result {
	return r.talker().Talk(cr, mode, addressee, text, check)
}

func (e homeEnv) Talk(id uint32, mode int32, text string) result.Result { // origin: Talk (operate.c)
	return e.r.cwTalk(id, mode, nil, &text, false)
}

// chatSender: o que os canais e a fala mandam ao cliente (sending.c)

// Sem conexão (jogador já saindo ou sem cliente) não há a quem mandar: o C
// ignora o envio. O assert direto derrubava o servidor no Destroy de um líder
// de party, que avisa os membros sem conexão (fix 003).
func (e chatSender) SendMessage(c any, mode int32, text string) {
	if s := sinkOf(c); s != nil {
		e.r.encoder().SendMessage(s, mode, text)
	}
}
func (e chatSender) SendTalk(c any, statement uint32, name string, mode int32, text string, data int32) {
	if s := sinkOf(c); s != nil {
		e.r.encoder().SendTalk(s, statement, name, mode, text, data)
	}
}
func (e chatSender) SendTalkChannel(c any, statement uint32, name string, mode, ch int32, text string) {
	if s := sinkOf(c); s != nil {
		e.r.encoder().SendTalkChannel(s, statement, name, mode, ch, text)
	}
}
func (e chatSender) SendTalkAt(c any, statement uint32, name string, mode, x, y, z int32, text string) {
	if s := sinkOf(c); s != nil {
		e.r.encoder().SendTalkPosition(s, statement, name, mode, x, y, z, text)
	}
}
func (e chatSender) SendCloseChannel(c any, ch int32) {
	if s := sinkOf(c); s != nil {
		encode.SendCloseChannel(s, ch)
	}
}

func (e playerEnv) ConnectionDie(p *player.Player) { // origin: TConnection::Die (connections.c)
	if s := e.r.connOf(p); s != nil {
		e.r.Net.Die(s)
	}
}
func (e playerEnv) CreatureDeath(p *player.Player) { p.Creature.Death() } // origin: TCreature::Death (crmain.c)
func (e playerEnv) DistributeExperience(p *player.Player, exp int32) { // origin: TCombat::DistributeExperiencePoints (crcombat.c)
	e.r.Registry.DistributeExperiencePoints(&p.Creature, uint32(exp), combatEnv(e))
}

// cmdEnv é o mundo dos comandos do cliente (receiving.c): os seis Env do
// decode.
type cmdEnv struct{ r *Realm }

// magicEnv é o mundo da magia (magic.c).
type magicEnv struct{ r *Realm }
