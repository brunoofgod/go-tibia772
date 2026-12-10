package realm

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/game/interfaces/protocol/encode"
)

// opSender e opConns: o que o operate.c manda às conexões (sending.c) e
// pergunta a elas (R7a). A conexão é a encode.Sink que o Net entrega; as
// que veem o mapa são também encode.Viewer.

func sinkOf(c any) encode.Sink   { s, _ := outside(c).(encode.Sink); return s }
func viewOf(c any) encode.Viewer { v, _ := outside(c).(encode.Viewer); return v }

// outside é a conexão vista pelo jogo: as entradas da lista de quem conhece
// a criatura trazem a TConnection da rede, que sabe o Sink dela.
func outside(c any) any {
	if h, ok := c.(interface{ Handle() any }); ok {
		return h.Handle()
	}
	return c
}

func (e opConns) State(c any) int32 { return e.r.Net.State(sinkOf(c)) } // origin: TConnection::State (connections.c)
func (e opConns) IsVisible(c any, x, y, z int32) bool { // origin: TConnection::IsVisible (connections.c)
	if v := viewOf(c); v != nil {
		return v.IsVisible(x, y, z)
	}
	return false
}

func (e opSender) SendMoveCreature(c any, id uint32, x, y, z int32) { // origin: SendMoveCreature (sending.c)
	if v := viewOf(c); v != nil {
		e.r.encoder().SendMoveCreature(v, id, x, y, z, mapEnv(e))
	}
}
func (e opSender) SendCreatureHealth(c any, id uint32) { // origin: SendCreatureHealth (sending.c)
	if v := viewOf(c); v != nil {
		e.r.encoder().SendCreatureHealth(v, id, mapEnv(e))
	}
}
func (e opSender) SendCreatureLight(c any, id uint32) { // origin: SendCreatureLight (sending.c)
	if v := viewOf(c); v != nil {
		e.r.encoder().SendCreatureLight(v, id, mapEnv(e))
	}
}
func (e opSender) SendCreatureOutfit(c any, id uint32) { // origin: SendCreatureOutfit (sending.c)
	if v := viewOf(c); v != nil {
		e.r.encoder().SendCreatureOutfit(v, id, mapEnv(e))
	}
}
func (e opSender) SendCreatureSpeed(c any, id uint32) { // origin: SendCreatureSpeed (sending.c)
	if v := viewOf(c); v != nil {
		e.r.encoder().SendCreatureSpeed(v, id, mapEnv(e))
	}
}
func (e opSender) SendCreatureSkull(c any, id uint32) { // origin: SendCreatureSkull (sending.c)
	if v := viewOf(c); v != nil {
		e.r.encoder().SendCreatureSkull(v, id, mapEnv(e))
	}
}
func (e opSender) SendCreatureParty(c any, id uint32) { // origin: SendCreatureParty (sending.c)
	if v := viewOf(c); v != nil {
		e.r.encoder().SendCreatureParty(v, id, mapEnv(e))
	}
}
func (e opSender) SendAddField(c any, x, y, z int32, obj world.Object) { // origin: SendAddField (sending.c)
	if v := viewOf(c); v != nil {
		e.r.encoder().SendAddField(v, x, y, z, obj, mapEnv(e))
	}
}
func (e opSender) SendChangeField(c any, x, y, z int32, obj world.Object) { // origin: SendChangeField (sending.c)
	if v := viewOf(c); v != nil {
		e.r.encoder().SendChangeField(v, x, y, z, obj, mapEnv(e))
	}
}
func (e opSender) SendDeleteField(c any, x, y, z int32, obj world.Object) { // origin: SendDeleteField (sending.c)
	if v := viewOf(c); v != nil {
		e.r.encoder().SendDeleteField(v, x, y, z, obj, mapEnv(e))
	}
}
func (e opSender) SendCreateInContainer(c any, w int32, obj world.Object) { // origin: SendCreateInContainer (sending.c)
	if v := viewOf(c); v != nil {
		e.r.encoder().SendCreateInContainer(v, w, obj, mapEnv(e))
	}
}
func (e opSender) SendChangeInContainer(c any, w int32, obj world.Object) { // origin: SendChangeInContainer (sending.c)
	if v := viewOf(c); v != nil {
		e.r.encoder().SendChangeInContainer(v, w, obj, mapEnv(e))
	}
}
func (e opSender) SendDeleteInContainer(c any, w int32, obj world.Object) { // origin: SendDeleteInContainer (sending.c)
	if v := viewOf(c); v != nil {
		e.r.encoder().SendDeleteInContainer(v, w, obj, mapEnv(e))
	}
}
func (e opSender) SendContainer(c any, w int32) { // origin: SendContainer (sending.c)
	if v := viewOf(c); v != nil {
		e.r.encoder().SendContainer(v, w, mapEnv(e))
	}
}
func (e opSender) SendSetInventory(c any, pos int32, obj world.Object) { // origin: SendSetInventory (sending.c)
	if v := viewOf(c); v != nil {
		e.r.encoder().SendSetInventory(v, pos, obj, mapEnv(e))
	}
}

// Os pacotes sem o mapa. Sem a conexão (o jogador saindo, o personagem
// sem cliente) não vai nada: o BeginSendData do original devolve falso com
// a conexão NULL.
func toClient(c any, send func(encode.Sink)) {
	if s := sinkOf(c); s != nil {
		send(s)
	}
}

func (e opSender) SendDeleteInventory(c any, pos int32) { // origin: SendDeleteInventory (sending.c)
	toClient(c, func(s encode.Sink) { encode.SendDeleteInventory(s, pos) })
}
func (e opSender) SendGraphicalEffect(c any, x, y, z, effect int32) { // origin: SendGraphicalEffect (sending.c)
	toClient(c, func(s encode.Sink) { encode.SendGraphicalEffect(s, x, y, z, effect) })
}
func (e opSender) SendTextualEffect(c any, x, y, z, color int32, text string) { // origin: SendTextualEffect (sending.c)
	toClient(c, func(s encode.Sink) { e.r.encoder().SendTextualEffect(s, x, y, z, color, text) })
}
func (e opSender) SendMissileEffect(c any, x1, y1, z1, x2, y2, z2, m int32) { // origin: SendMissileEffect (sending.c)
	toClient(c, func(s encode.Sink) { encode.SendMissileEffect(s, x1, y1, z1, x2, y2, z2, m) })
}
func (e opSender) SendCloseTrade(c any) { // origin: SendCloseTrade (sending.c)
	toClient(c, func(s encode.Sink) { encode.SendCloseTrade(s) })
}
func (e opSender) SendMessage(c any, mode int32, text string) { // origin: SendMessage (sending.c)
	toClient(c, func(s encode.Sink) { e.r.encoder().SendMessage(s, mode, text) })
}
func (e opSender) SendCloseContainer(c any, w int32) { // origin: SendCloseContainer (sending.c)
	toClient(c, func(s encode.Sink) { encode.SendCloseContainer(s, w) })
}

// mapEnv: o resto do mapa como o cliente o vê (encode.ItemEnv)

func (e mapEnv) Attribute(obj world.Object, a item.InstanceAttribute) uint32 {
	return e.r.Store.Attribute(obj, a)
}
func (e mapEnv) Container(obj world.Object) world.Object { return e.r.Store.Container(obj) }
func (e mapEnv) FirstContainerObject(con world.Object) world.Object { // origin: GetFirstContainerObject (map.c)
	return e.r.Store.FirstInContainer(con)
}
func (e mapEnv) CountAll(obj world.Object) int32         { return e.r.info().CountAll(obj) }         // origin: CountObjects (info.c)
func (e mapEnv) CountInContainer(con world.Object) int32 { return e.r.info().CountInContainer(con) } // origin: CountObjectsInContainer (info.c)
func (e mapEnv) RNum(obj world.Object) int32             { return e.r.info().RNum(obj) }             // origin: GetObjectRNum (info.c)
func (e mapEnv) LiquidColor(l uint32) int32              { return e.r.info().LiquidColor(l) }        // origin: GetLiquidColor (info.c)
func (e mapEnv) Health(c *creature.Creature) int32       { return c.Health(e.r.Log) }                // origin: TCreature::GetHealth (crmain.c)
func (e mapEnv) Speed(c *creature.Creature) int32        { return c.Speed(e.r.Log) }                 // origin: TCreature::GetSpeed (crmain.c)
func (e mapEnv) Light(c *creature.Creature) (int32, int32) { // origin: GetCreatureLight (info.c)
	return e.r.info().CreatureLight(c.ID)
}

// PlayerkillingMark e PartyMark: as marcas que o jogador c mostra a quem
// vê pela conexão v (só os jogadores têm).
func (e mapEnv) PlayerkillingMark(c *creature.Creature, v encode.Viewer) uint8 { // origin: TPlayer::GetPlayerkillingMark (crplayer.c)
	if p := e.r.playerOf(c); p != nil {
		return uint8(p.PlayerkillingMark(e.r.playerOfSink(v)))
	}
	return 0
}
func (e mapEnv) PartyMark(c *creature.Creature, v encode.Viewer) uint8 { // origin: TPlayer::GetPartyMark (crplayer.c)
	if p := e.r.playerOf(c); p != nil {
		return uint8(p.PartyMark(e.r.playerOfSink(v)))
	}
	return 0
}

func (e opCreatures) InspectTrade(p *player.Player, own bool, pos int32) world.Object { // origin: TPlayer::InspectTrade (crplayer.c)
	return p.InspectTrade(own, pos)
}
func (e opCreatures) RejectTrade(p *player.Player) { p.RejectTrade() } // origin: TPlayer::RejectTrade (crplayer.c)
