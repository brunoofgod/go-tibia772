package itemaction

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/objectinfo"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/player"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// Sender são os envios ao cliente (sending.c). conn é a TConnection,
// opaca (nil: nenhuma).
type Sender interface {
	SendMoveCreature(conn any, id uint32, x, y, z int32)
	SendCreatureHealth(conn any, id uint32)
	SendCreatureLight(conn any, id uint32)
	SendCreatureOutfit(conn any, id uint32)
	SendCreatureSpeed(conn any, id uint32)
	SendCreatureSkull(conn any, id uint32)
	SendCreatureParty(conn any, id uint32)
	SendAddField(conn any, x, y, z int32, obj world.Object)
	SendChangeField(conn any, x, y, z int32, obj world.Object)
	SendDeleteField(conn any, x, y, z int32, obj world.Object)
	SendCreateInContainer(conn any, window int32, obj world.Object)
	SendChangeInContainer(conn any, window int32, obj world.Object)
	SendDeleteInContainer(conn any, window int32, obj world.Object)
	SendSetInventory(conn any, pos int32, obj world.Object)
	SendDeleteInventory(conn any, pos int32)
	SendGraphicalEffect(conn any, x, y, z, effect int32)
	SendTextualEffect(conn any, x, y, z, color int32, text string)
	SendMissileEffect(conn any, x1, y1, z1, x2, y2, z2, missile int32)
	SendCloseTrade(conn any)
	SendMessage(conn any, mode int32, text string)
	SendCloseContainer(conn any, window int32)
	SendContainer(conn any, window int32)
}

// Conns é o que o anúncio pergunta à conexão (communication.c).
type Conns interface {
	State(conn any) int32                   // TConnection::State
	IsVisible(conn any, x, y, z int32) bool // TConnection::IsVisible
}

// Creatures são os métodos das criaturas e dos jogadores que o anúncio
// chama (crmain.c, cract.c, crplayer.c).
type Creatures interface {
	// CreatureMoveStimulus é o virtual de c: a criatura id mudou (kind).
	CreatureMoveStimulus(c *creature.Creature, id uint32, kind int32)
	NotifyChangeInventory(c *creature.Creature) // TCreature::NotifyChangeInventory (cract.c)
	InspectTrade(p *player.Player, own bool, pos int32) world.Object
	RejectTrade(p *player.Player)
	// MovePossible é o virtual TCreature::MovePossible(x, y, z, execute,
	// jump) de c (crmove.c).
	// O RESULT que o virtual lança volta junto (NOERROR: nenhum).
	MovePossible(c *creature.Creature, x, y, z int32, execute, jump bool) (bool, result.Result)
	IsPeaceful(c *creature.Creature) bool // o virtual TCreature::IsPeaceful
	// Os avisos da criatura (cract.c): posta no mapa, apagada, depois e
	// antes de andar (para o objeto dest).
	NotifyCreate(c *creature.Creature)
	NotifyDelete(c *creature.Creature)
	NotifyGo(c *creature.Creature)
	NotifyTurn(c *creature.Creature, dest world.Object)
}

// Log recebe o error() e o print() do original.
type Log interface {
	Error(text string)
	Print(level int32, text string)
}

// Operator é o que operate.c usa do mundo: o mapa, os tipos, as
// criaturas, o corpo e os acessos, os jogadores, as conexões e os envios.
type Operator struct {
	Store     *world.Store
	Catalog   *item.Catalog
	Registry  *creature.Registry
	Races     *creature.Races
	WorldType func() int32 // WorldType: 0 normal, 1 sem PvP, 2 PvP sem punição
	Info      *objectinfo.Info
	Player    func(c *creature.Creature) *player.Player // o TPlayer da criatura (jogadores)
	Conn      func(c *creature.Creature) any            // TCreature::Connection (nil: nenhuma)
	Send      Sender
	Conns     Conns
	Creatures Creatures
	Events    Events
	Log       Log
	Uses      UseHandlers // os usos de cada tipo (moveuse.c), para Use
}

// Os tipos de anúncio (do campo, do container, do inventário).
const (
	AnnounceDelete = 0
	AnnounceCreate = 1
	AnnounceChange = 2
)

// Os tipos de AnnounceChangedCreature.
const (
	ChangedHealth = 1
	ChangedLight  = 2
	ChangedOutfit = 3
	ChangedSpeed  = 4
	ChangedSkull  = 5
	ChangedParty  = 6
)

const (
	connGame       = 4 // TConnection::State de quem está no jogo
	knownInvisible = 2 // TKnownCreature::State: fora da vista
	maskPlayers    = 1
	maskAll        = 7
	numWindows     = 16
	moveFar        = 20 // além disso, um movimento avisa os dois lados separados
	moveKind       = 3  // o NotifyAllCreatures de um movimento
	textBuffer     = 10 // o texto de TextualEffect (com o 0)
)

func (o *Operator) errorf(format string, args ...any) { o.Log.Error(fmt.Sprintf(format, args...)) }

func abs(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// player é GetPlayer(id) (crplayer.c): o jogador, ou nil (com o erro se a
// criatura não é jogador).
func (o *Operator) player(id uint32) *player.Player {
	c := o.Registry.Get(id)
	if c == nil {
		return nil
	}
	if c.Type != creature.TypePlayer {
		o.errorf("GetPlayer: Kreatur ist kein Spieler.\n")
		return nil
	}
	return o.Player(c)
}

// players visita, com a conexão, cada jogador conectado que a busca acha.
func (o *Operator) players(f *creature.Find, each func(p *player.Player, conn any) bool) {
	for id := f.Next(); id != 0; id = f.Next() {
		p := o.player(id)
		if p == nil {
			continue
		}
		conn := o.Conn(&p.Creature)
		if conn == nil {
			continue
		}
		if !each(p, conn) {
			return
		}
	}
}

// AnnounceMovingCreature avisa quem vê o caminho que a criatura id vai a
// dest.
// origin: AnnounceMovingCreature @0x0808e2c0 (operate.c)
func (o *Operator) AnnounceMovingCreature(id uint32, dest world.Object) {
	c := o.Registry.Get(id)
	if c == nil {
		o.errorf("AnnounceMovingCreature: Kreatur %d existiert nicht.\n", int32(id))
		return
	}
	x, y, z := o.Store.Coordinates(dest)
	f := o.Registry.FindAround(abs(x-c.Position.X)/2+17, abs(y-c.Position.Y)/2+15, (x+c.Position.X)/2,
		(y+c.Position.Y)/2, maskPlayers)
	o.players(f, func(p *player.Player, conn any) bool {
		o.Send.SendMoveCreature(conn, id, x, y, z)
		return true
	})
}

// AnnounceChangedCreature avisa as conexões que conhecem a criatura (e
// ainda a veem; as que não veem ficam marcadas) da mudança kind.
// origin: AnnounceChangedCreature @0x0808e400 (operate.c)
func (o *Operator) AnnounceChangedCreature(id uint32, kind int32) {
	c := o.Registry.Get(id)
	if c == nil {
		o.errorf("AnnounceChangedCreature: Kreatur %d existiert nicht (Type=%d).\n", int32(id), kind)
		return
	}
	for k := c.FirstKnowingConnection; k != nil; k = k.Next {
		conn := k.Conn
		if o.Conns.State(conn) != connGame || k.State == knownInvisible {
			continue
		}
		if !o.Conns.IsVisible(conn, c.Position.X, c.Position.Y, c.Position.Z) {
			k.State = knownInvisible
			continue
		}
		switch kind {
		case ChangedHealth:
			o.Send.SendCreatureHealth(conn, id)
		case ChangedLight:
			o.Send.SendCreatureLight(conn, id)
		case ChangedOutfit:
			o.Send.SendCreatureOutfit(conn, id)
		case ChangedSpeed:
			o.Send.SendCreatureSpeed(conn, id)
		case ChangedSkull:
			o.Send.SendCreatureSkull(conn, id)
		case ChangedParty:
			o.Send.SendCreatureParty(conn, id)
		}
	}
}

// AnnounceChangedField avisa quem vê o campo de obj que ele foi posto,
// mudou ou saiu.
// QUIRK: um tipo inválido só é registrado quando alguém vê o campo, e para
// o anúncio.
// origin: AnnounceChangedField @0x0808e530 (operate.c)
func (o *Operator) AnnounceChangedField(obj world.Object, kind int32) {
	if !o.Store.Exists(obj) {
		o.errorf("AnnounceChangedField: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	x, y, z := o.Store.Coordinates(obj)
	o.players(o.Registry.FindAround(16, 14, x, y, maskPlayers), func(p *player.Player, conn any) bool {
		if !o.Conns.IsVisible(conn, x, y, z) {
			return true
		}
		switch kind {
		case AnnounceCreate:
			o.Send.SendAddField(conn, x, y, z, obj)
		case AnnounceChange:
			o.Send.SendChangeField(conn, x, y, z, obj)
		case AnnounceDelete:
			o.Send.SendDeleteField(conn, x, y, z, obj)
		default:
			o.errorf("AnnounceChangedField: Ung\xfcltiger Typ %d.\n", kind)
			return false
		}
		return true
	})
}

// AnnounceChangedContainer avisa quem está perto e tem o container de obj
// aberto, em cada janela.
// origin: AnnounceChangedContainer @0x0808e6d0 (operate.c)
func (o *Operator) AnnounceChangedContainer(obj world.Object, kind int32) {
	if !o.Store.Exists(obj) {
		o.errorf("AnnounceChangedContainer: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	o.players(o.Registry.FindNearObject(1, 1, obj, maskPlayers), func(p *player.Player, conn any) bool {
		for win := int32(0); win < numWindows; win++ {
			if p.OpenContainer(win) != o.Store.Container(obj) {
				continue
			}
			switch kind {
			case AnnounceCreate:
				o.Send.SendCreateInContainer(conn, win, obj)
			case AnnounceChange:
				o.Send.SendChangeInContainer(conn, win, obj)
			case AnnounceDelete:
				o.Send.SendDeleteInContainer(conn, win, obj)
			default:
				o.errorf("AnnounceChangedContainer: Ung\xfcltiger Typ %d.\n", kind)
				return false
			}
		}
		return true
	})
}

// AnnounceChangedInventory avisa o jogador do corpo onde obj está.
// origin: AnnounceChangedInventory @0x0808e830 (operate.c)
func (o *Operator) AnnounceChangedInventory(obj world.Object, kind int32) {
	if !o.Store.Exists(obj) {
		o.errorf("AnnounceChangedInventory: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	c := o.Registry.Get(o.Info.CreatureID(obj))
	if c == nil {
		o.errorf("AnnounceChangedInventory: Objekt liegt in keinem Inventory.\n")
		return
	}
	if c.Type != creature.TypePlayer {
		return
	}
	switch {
	case kind == AnnounceDelete:
		o.Send.SendDeleteInventory(o.Conn(c), o.Info.BodyPosition(obj))
	case kind < 0 || kind > AnnounceChange:
		o.errorf("AnnounceChangedInventory: Ung\xfcltiger Typ %d.\n", kind)
	default:
		o.Send.SendSetInventory(o.Conn(c), o.Info.BodyPosition(obj), obj)
	}
}

// AnnounceChangedObject avisa, conforme onde obj está: no campo, num corpo
// ou num container.
// origin: AnnounceChangedObject @0x0808e920 (operate.c)
func (o *Operator) AnnounceChangedObject(obj world.Object, kind int32) {
	st := o.Store
	if !st.Exists(obj) {
		o.errorf("AnnounceChangedObject: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	t := st.Type(st.Container(obj)).ID()
	switch {
	case t == item.MapContainer:
		o.AnnounceChangedField(obj, kind)
	case t >= 1 && t <= 10:
		o.AnnounceChangedInventory(obj, kind)
	default:
		o.AnnounceChangedContainer(obj, kind)
	}
}

// visible visita os jogadores perto de x/y que veem x/y/z.
func (o *Operator) visible(x, y, z int32, each func(conn any)) {
	o.players(o.Registry.FindAround(16, 14, x, y, maskPlayers), func(p *player.Player, conn any) bool {
		if o.Conns.IsVisible(conn, x, y, z) {
			each(conn)
		}
		return true
	})
}

// AnnounceGraphicalEffect mostra o efeito a quem vê o campo.
// origin: AnnounceGraphicalEffect @0x0808ea10 (operate.c)
func (o *Operator) AnnounceGraphicalEffect(x, y, z, effect int32) {
	if !o.Store.IsOnMap(x, y, z) {
		return
	}
	o.visible(x, y, z, func(conn any) { o.Send.SendGraphicalEffect(conn, x, y, z, effect) })
}

// AnnounceTextualEffect mostra o texto a quem vê o campo.
// origin: AnnounceTextualEffect @0x0808eae0 (operate.c)
func (o *Operator) AnnounceTextualEffect(x, y, z, color int32, text string) {
	if !o.Store.IsOnMap(x, y, z) {
		return
	}
	o.visible(x, y, z, func(conn any) { o.Send.SendTextualEffect(conn, x, y, z, color, text) })
}

// AnnounceMissile mostra o projétil a quem vê um dos dois campos.
// origin: AnnounceMissile @0x0808ebc0 (operate.c)
func (o *Operator) AnnounceMissile(x1, y1, z1, x2, y2, z2, missile int32) {
	if !o.Store.IsOnMap(x1, y1, z1) || !o.Store.IsOnMap(x2, y2, z2) {
		return
	}
	f := o.Registry.FindAround(abs(x1-x2)/2+17, abs(y1-y2)/2+15, (x1+x2)/2, (y1+y2)/2, maskPlayers)
	o.players(f, func(p *player.Player, conn any) bool {
		if o.Conns.IsVisible(conn, x1, y1, z1) || o.Conns.IsVisible(conn, x2, y2, z2) {
			o.Send.SendMissileEffect(conn, x1, y1, z1, x2, y2, z2, missile)
		}
		return true
	})
}

// NotifyCreature avisa a criatura id de que o inventário dela mudou (com
// um objeto que dá luz, também os que a veem).
// origin: NotifyCreature(unsigned long, Object, bool) @0x08091210 (operate.c)
func (o *Operator) NotifyCreature(id uint32, obj world.Object, inventory bool) {
	if id == 0 || o.Store.Type(obj).IsCreature() {
		return
	}
	o.NotifyCreatureType(id, o.Store.Type(obj), inventory)
}

// NotifyCreatureType é NotifyCreature com o tipo do objeto.
// origin: NotifyCreature(unsigned long, ObjectType, bool) @0x080912c0 (operate.c)
func (o *Operator) NotifyCreatureType(id uint32, t item.ObjectType, inventory bool) {
	if id == 0 {
		return
	}
	c := o.Registry.Get(id)
	if c == nil {
		o.errorf("NotifyCreature: Kreatur existiert nicht.\n")
		return
	}
	if t.HasFlag(item.FlagLight) && inventory {
		o.AnnounceChangedCreature(id, ChangedLight)
	}
	o.Creatures.NotifyChangeInventory(c)
}

// NotifyAllCreatures avisa as criaturas perto da criatura de obj de que
// ela mudou (kind); num movimento (3), perto dos dois campos (separados se
// longe), como a mudança 2.
// origin: NotifyAllCreatures @0x08091360 (operate.c)
func (o *Operator) NotifyAllCreatures(obj world.Object, kind int32, old world.Object) {
	st := o.Store
	if !st.Exists(obj) {
		o.errorf("NotifyAllCreatures: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	if !st.Type(obj).IsCreature() {
		return
	}
	stimulus := func(f *creature.Find, k int32) {
		for id := f.Next(); id != 0; id = f.Next() {
			cid := st.CreatureID(obj)
			o.Creatures.CreatureMoveStimulus(o.Registry.Get(id), cid, k)
		}
	}
	if kind != moveKind {
		stimulus(o.Registry.FindNearObject(10, 10, obj, maskAll), kind)
		return
	}
	if !st.Exists(old) {
		o.errorf("NotifyAllCreatures: \xdcbergebener alter Container existiert nicht.\n")
		return
	}
	x1, y1, _ := st.Coordinates(obj)
	x2, y2, _ := st.Coordinates(old)
	if abs(x1-x2) > moveFar || abs(y1-y2) > moveFar {
		stimulus(o.Registry.FindAround(10, 10, x2, y2, maskAll), 2)
		stimulus(o.Registry.FindAround(10, 10, x1, y1, maskAll), 2)
		return
	}
	stimulus(o.Registry.FindAround((abs(x1-x2)+1)/2+10, (abs(y1-y2)+1)/2+10, (x1+x2)/2, (y1+y2)/2, maskAll), 2)
}

// inside diz se, subindo de a pelos containers até o campo, aparece b.
func (o *Operator) inside(a, b world.Object) bool {
	st := o.Store
	hit := false
	for st.Type(a).ID() != item.MapContainer {
		if a == b {
			hit = true
		}
		a = st.Container(a)
	}
	return hit
}

// NotifyTrades cancela a troca de quem está perto e oferece obj, algo que
// o contém ou algo dentro dele.
// origin: NotifyTrades @0x080916a0 (operate.c)
func (o *Operator) NotifyTrades(obj world.Object) {
	st := o.Store
	if !st.Exists(obj) {
		o.errorf("NotifyTrades: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	if st.Type(obj).IsCreature() {
		return
	}
	f := o.Registry.FindNearObject(12, 10, obj, maskPlayers)
	for id := f.Next(); id != 0; id = f.Next() {
		p := o.player(id)
		if p == nil {
			o.errorf("NotifyTrade: Spieler existiert nicht.\n")
			continue
		}
		trade := o.Creatures.InspectTrade(p, true, 0)
		if trade == world.None {
			continue
		}
		if trade != obj && !o.inside(obj, trade) && !o.inside(trade, obj) {
			continue
		}
		conn := o.Conn(&p.Creature)
		o.Send.SendCloseTrade(conn)
		o.Send.SendMessage(conn, 0x17, "Trade cancelled.")
		o.Creatures.RejectTrade(p)
	}
}

// NotifyDepot soma delta ao espaço livre do depot aberto do jogador id, se
// obj está nele. Devolve o RESULT que o original lança (o objeto que não
// existe).
// origin: NotifyDepot @0x080918c0 (operate.c)
func (o *Operator) NotifyDepot(id uint32, obj world.Object, delta int32) result.Result {
	st := o.Store
	if id == 0 {
		return result.NoError
	}
	c := o.Registry.Get(id)
	if c == nil {
		o.errorf("NotifyDepot: Kreatur %d existiert nicht.\n", id)
		return result.NoError
	}
	if !st.Exists(obj) {
		o.errorf("NotifyDepot: Objekt existiert nicht.\n")
		return result.Error
	}
	if c.Type != creature.TypePlayer {
		return result.NoError
	}
	p := o.Player(c)
	if p.Depot == world.None {
		return result.NoError
	}
	for ; st.Type(obj).ID() != item.MapContainer; obj = st.Container(obj) {
		if p.Depot == obj {
			p.DepotSpace += delta
			o.Log.Print(3, fmt.Sprintf("Neuer Depot-Freiraum f\xfcr %s: %d\n", p.Name, p.DepotSpace))
			return result.NoError
		}
	}
	return result.NoError
}

// CloseContainer fecha a janela de quem está perto e tem con (ou algo em
// con) aberto: sempre com force; sem, só quem não alcança mais, e os
// outros recebem a janela de novo.
// origin: CloseContainer @0x08091a00 (operate.c)
func (o *Operator) CloseContainer(con world.Object, force bool) {
	st := o.Store
	if !st.Exists(con) {
		o.errorf("CloseContainer: \xdcbergebener Container existiert nicht.\n")
		return
	}
	if st.Type(con).IsCreature() {
		return
	}
	f := o.Registry.FindNearObject(12, 10, con, maskPlayers)
	for id := f.Next(); id != 0; id = f.Next() {
		p := o.player(id)
		if p == nil {
			o.errorf("CloseContainer: Spieler existiert nicht.\n")
			continue
		}
		for win := int32(0); win < numWindows; win++ {
			hit := false
			for open := p.OpenContainer(win); open != world.None && st.Type(open).ID() != item.MapContainer; open = st.Container(open) {
				if open == con {
					hit = true
				}
			}
			if !hit {
				continue
			}
			if !force && o.Info.Accessible(p.ID, con, 1) {
				o.Send.SendContainer(o.Conn(&p.Creature), win)
				continue
			}
			p.SetOpenContainer(win, world.None)
			o.Send.SendCloseContainer(o.Conn(&p.Creature), win)
		}
	}
}

// GraphicalEffectAt é GraphicalEffect(x, y, z, effect).
// origin: GraphicalEffect(int, int, int, int) @0x080946e0 (operate.c)
func (o *Operator) GraphicalEffectAt(x, y, z, effect int32) {
	o.AnnounceGraphicalEffect(x, y, z, effect)
}

// GraphicalEffect mostra o efeito no campo de obj (nada se ele não existe).
// origin: GraphicalEffect(Object, int) @0x080946f0 (operate.c)
func (o *Operator) GraphicalEffect(obj world.Object, effect int32) {
	if !o.Store.Exists(obj) {
		return
	}
	x, y, z := o.Store.Coordinates(obj)
	o.AnnounceGraphicalEffect(x, y, z, effect)
}

// TextualEffect mostra o texto (já formatado) no campo de obj.
// QUIRK: o texto vai cortado em 9 bytes (o buffer de 10 do vsnprintf).
// origin: TextualEffect @0x08094760 (operate.c)
func (o *Operator) TextualEffect(obj world.Object, color int32, text string) {
	st := o.Store
	if !st.Exists(obj) {
		o.errorf("TextualEffect: \xdcbergebener Mapcontainer existiert nicht.\n")
		return
	}
	if st.Type(obj).ID() != item.MapContainer {
		obj = st.MapContainerOf(obj)
	}
	if len(text) > textBuffer-1 {
		text = text[:textBuffer-1]
	}
	x, y, z := st.Coordinates(obj)
	o.AnnounceTextualEffect(x, y, z, color, text)
}

// Missile mostra o projétil de from a to.
// origin: Missile @0x08094850 (operate.c)
func (o *Operator) Missile(from, to world.Object, missile int32) {
	st := o.Store
	if !st.Exists(from) {
		o.errorf("Missile: \xdcbergebener Startpunkt existiert nicht.\n")
		return
	}
	if !st.Exists(to) {
		o.errorf("Missile: \xdcbergebener Zielpunkt existiert nicht.\n")
		return
	}
	x1, y1, z1 := st.Coordinates(from)
	x2, y2, z2 := st.Coordinates(to)
	o.AnnounceMissile(x1, y1, z1, x2, y2, z2, missile)
}
