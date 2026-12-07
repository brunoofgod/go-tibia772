package realm

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/monster"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/npc"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/encode"
)

// O resto do jogador ligado na R7b: os temporizadores dos skills (veneno,
// fogo, energia), a lista VIP, a party, o NPC que negocia e as respostas
// do escritor.

// cwSkillDamage é o dano do temporizador (TSkillPoison, TSkillBurning e
// TSkillEnergy::Event): TCreature::Damage(GetCreature(origem), amount,
// tipo), com a origem do dano desse tipo. O RESULT que o Damage lança não
// é tratado no Event; aqui, ele se perde.
func (r *Realm) cwSkillDamage(c *creature.Creature, damageType, amount int32) {
	var origin uint32
	switch damageType {
	case skill.DamagePoison:
		origin = c.PoisonDamageOrigin
	case skill.DamageFire:
		origin = c.FireDamageOrigin
	case skill.DamageEnergy:
		origin = c.EnergyDamageOrigin
	}
	r.cwDamage(c, r.Registry.Get(origin), amount, damageType) // origin: TCreature::Damage (crmain.c)
}

// cwOnAvoidField é o laço do Event: há no campo da criatura um objeto
// AVOID cujo AVOIDDAMAGETYPES é igual ao tipo (TSkillPoison::Event
// @0x080c99b0 compara com ==).
func (r *Realm) cwOnAvoidField(c *creature.Creature, damageType int32) bool {
	for obj := r.Store.FirstObject(c.Position.X, c.Position.Y, c.Position.Z); obj != world.None; obj = r.Store.Next(obj) {
		t := r.Store.Type(obj)
		if t.HasFlag(item.FlagAvoid) && t.Attribute(item.AttrAvoidDamageTypes) == uint32(damageType) {
			return true
		}
	}
	return false
}

// o dono dos skills das criaturas do realm: o jogador usa o dele; o
// monstro e o NPC não têm conexão, vocação nem CheckState

func (o skillOwner) player() *player.Player { return o.r.playerOf(o.c) }
func (o skillOwner) CheckState() {
	if p := o.player(); p != nil {
		p.CheckState() // origin: TPlayer::CheckState (crplayer.c)
	}
}
func (o skillOwner) SendPlayerData()   { o.r.cwSendPlayerData(o.c) }
func (o skillOwner) SendPlayerSkills() { o.r.cwSendPlayerSkills(o.c) }
func (o skillOwner) SendMessage(mode int, text string) {
	o.r.cwSendMessage(o.c, int32(mode), text)
}
func (o skillOwner) Profession() uint8 {
	if p := o.player(); p != nil {
		return p.ActiveProfession() // origin: TPlayer::GetActiveProfession (crplayer.c)
	}
	return 0
}
func (o skillOwner) Damage(damageType, amount int32)    { o.r.cwSkillDamage(o.c, damageType, amount) }
func (o skillOwner) OnAvoidField(damageType int32) bool { return o.r.cwOnAvoidField(o.c, damageType) }

// playerEnv: os mesmos para o dono dos skills do TPlayer

func (e playerEnv) Damage(p *player.Player, damageType, amount int32) {
	e.r.cwSkillDamage(&p.Creature, damageType, amount)
}
func (e playerEnv) OnAvoidField(p *player.Player, damageType int32) bool {
	return e.r.cwOnAvoidField(&p.Creature, damageType)
}
func (e playerEnv) NotifyAllCreatures(p *player.Player, kind int) { // origin: NotifyAllCreatures (operate.c)
	e.r.operator().NotifyAllCreatures(p.Object, int32(kind), world.None)
}

// a lista VIP e os pedidos

// IdentifyPlayer é o IdentifyPlayer(name, true, true) da lista.
func (e playerEnv) IdentifyPlayer(name string) (int, *player.Player) {
	code, c := e.r.cwIdentifyPlayer(name, true, true)
	if c == nil {
		return int(code), nil
	}
	return int(code), e.r.playerOf(c)
}
func (e playerEnv) AddBuddyOrder(p *player.Player, id uint32) { // origin: AddBuddyOrder (writer.c)
	e.r.Writer.Queues.AddBuddyOrder(e.r.orderCreature(&p.Creature), id)
}
func (e playerEnv) RemoveBuddyOrder(p *player.Player, id uint32) { // origin: RemoveBuddyOrder (writer.c)
	e.r.Writer.Queues.RemoveBuddyOrder(e.r.orderCreature(&p.Creature), id)
}
func (e playerEnv) CloseProcessedRequests(gm uint32) { // origin: CloseProcessedRequests (crplayer.c)
	e.r.syncOnline().CloseProcessedRequests(gm, listSender(e))
}
func (e playerEnv) SendFinishRequest(gm *player.Player, name string) { // origin: SendFinishRequest (sending.c)
	if s := e.r.connOf(gm); s != nil {
		encode.SendFinishRequest(s, name)
	}
}
func (e listSender) SendBuddyData(c any, id uint32, name string, online bool) { // origin: SendBuddyData (sending.c)
	if s := sinkOf(c); s != nil {
		encode.SendBuddyData(s, id, name, online)
	}
}
func (e listSender) SendBuddyStatus(c any, id uint32, online bool) { // origin: SendBuddyStatus (sending.c)
	if s := sinkOf(c); s != nil {
		encode.SendBuddyStatus(s, id, online)
	}
}
func (e listSender) SendTalk(c any, statement uint32, name string, mode int32, text string, data int32) {
	if s := sinkOf(c); s != nil {
		e.r.encoder().SendTalk(s, statement, name, mode, text, data) // origin: SendTalk (sending.c)
	}
}

// partySender: o que a party manda ao cliente (sending.c)

func (e partySender) SendCreatureParty(c any, id uint32) { opSender(e).SendCreatureParty(c, id) }
func (e partySender) SendCreatureSkull(c any, id uint32) { // origin: SendCreatureSkull (sending.c)
	if v := viewOf(c); v != nil {
		e.r.encoder().SendCreatureSkull(v, id, mapEnv(e))
	}
}
func (e partySender) SendMessage(c any, mode int32, text string) {
	chatSender(e).SendMessage(c, mode, text)
}
func (e partySender) SendResult(c any, res result.Result) { // origin: SendResult (sending.c)
	if s := sinkOf(c); s != nil {
		e.r.encoder().SendResult(s, int32(res), sessionEnv(e))
	}
}

// o NPC que negocia (npc.NPCEnv)

func (e npcVirtEnv) CalculateChange(amount int32, one, hundred, tenThousand *int32) {
	e.r.info().Change(amount, one, hundred, tenThousand) // origin: CalculateChange (info.c)
}
func (e npcVirtEnv) CountInventoryMoney(id uint32) int32 { return e.r.info().InventoryMoney(id) } // origin: CountInventoryMoney (info.c)
func (e npcVirtEnv) CreateAtCreature(id uint32, t item.ObjectType, value uint32) result.Result {
	_, res := e.r.cwCreateAtCreature(id, t, value)
	return res
}
func (e npcVirtEnv) Enqueue(n *npc.NPC, id uint32, text string) { n.Enqueue(id, &text, e) } // origin: TNPC::Enqueue (crnonpl.c)
func (e npcVirtEnv) GetMoney(n *npc.NPC, amount int32)          { n.GetMoney(amount, e) }   // origin: TNPC::GetMoney (crnonpl.c)
func (e npcVirtEnv) GiveTo(n *npc.NPC, t item.ObjectType, amount int32) { // origin: TNPC::GiveTo (crnonpl.c)
	n.GiveTo(t, amount, e)
}
func (e npcVirtEnv) NewMonster(race, x, y, z, home int32, master uint32) { // origin: TMonster::TMonster (crnonpl.c)
	monster.New(race, x, y, z, home, master, &e.r.Nonplayers, homeEnv(e))
}

// RaceDefined: a raça de 1 a 511 com o nome nos dados.
func (e npcVirtEnv) RaceDefined(race int32) bool {
	return race >= 1 && race < int32(len(e.r.Races.Data)) && e.r.Races.Data[race].Name != ""
}
func (e npcVirtEnv) SpellLevel(nr int32) int32 { return e.r.Magic.SpellLevel(nr) } // origin: GetSpellLevel (magic.c)

// notifyEnv: o virtual IdleStimulus e a saída da casa

func (e notifyEnv) IdleStimulus(c *creature.Creature) { e.r.idleStimulus(c) }
func (e notifyEnv) ExitPosition(h uint16, x, y, z *int32) { // origin: GetExitPosition (houses.c)
	if p, ok := e.r.Houses.ExitPosition(h); ok {
		*x, *y, *z = p.X, p.Y, p.Z
	}
}

// replyEnv: as respostas do escritor (writer.c) para os jogadores online

func (e replyEnv) SendMessage(c any, mode int32, text string) {
	chatSender(e).SendMessage(c, mode, text)
}

// PlayerByName é o GetPlayer(nome): a criatura do jogador online.
func (e replyEnv) PlayerByName(name string) (any, bool) {
	if o := e.r.syncOnline().ByName(name); o != nil { // origin: GetPlayer(char*) (crplayer.c)
		if c := e.r.Registry.Get(o.ID); c != nil {
			return c, true
		}
	}
	return nil, false
}
func (e replyEnv) GraphicalEffect(cr any, effect int32) { // origin: GraphicalEffect(Object, int) (operate.c)
	if c, ok := cr.(*creature.Creature); ok {
		e.r.cwObjectEffect(c.Object, effect)
	}
}
func (e replyEnv) StartLogout(cr any, force, stopFight bool) { // origin: TCreature::StartLogout (crmain.c)
	if c, ok := cr.(*creature.Creature); ok {
		e.r.cwStartLogout(c, force, stopFight)
	}
}
