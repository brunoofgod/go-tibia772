package encode

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
)

// Os containers, o inventário, a troca e as atualizações de criatura
// (sending.c, fatia 2b).

// ItemEnv é o mundo dos containers, do inventário e da troca.
type ItemEnv interface {
	MapEnv
	Container(obj world.Object) world.Object
	FirstContainerObject(con world.Object) world.Object
	CountInContainer(con world.Object) int32 // CountObjectsInContainer
	CountAll(obj world.Object) int32         // CountObjects(Object): obj e tudo dentro
	BodyObject(id uint32, pos int32) world.Object
	ConnPlayer(v Viewer) *creature.Creature // TConnection::GetPlayer (nil: nenhum)
	OpenContainer(p *creature.Creature, window int32) world.Object
	PlayerByID(id uint32) *creature.Creature // GetPlayer(unsigned long)
}

const (
	maxContainerItems = 36
	firstBodyPosition = 1
	lastBodyPosition  = 10
)

// sendItem escreve uma coisa: o tipo (ou o disfarce), a cor do líquido e a
// quantidade.
func sendItem(s Sink, obj world.Object, env MapEnv) {
	t := env.Type(obj)
	id := uint16(t.ID())
	if t.HasFlag(item.FlagDisguise) {
		id = uint16(t.Attribute(item.AttrDisguiseTarget))
	}
	s.Word(id)
	if t.HasFlag(item.FlagLiquidContainer) {
		s.Byte(byte(env.LiquidColor(env.Attribute(obj, item.InstanceContainerLiquidType))))
	}
	if t.HasFlag(item.FlagLiquidPool) {
		s.Byte(byte(env.LiquidColor(env.Attribute(obj, item.InstancePoolLiquidType))))
	}
	if t.HasFlag(item.FlagCumulative) {
		s.Byte(byte(env.Attribute(obj, item.InstanceAmount)))
	}
}

// SendContainer abre a janela window com o container que o jogador abriu
// nela: o tipo, o nome, a capacidade, se há um container acima e os
// primeiros 36 objetos.
//
// origin: SendContainer @0x080ce7e0 (sending.c)
func (e *Encoder) SendContainer(v Viewer, window int32, env ItemEnv) {
	if !v.Begin() {
		return
	}
	v.Byte(0x6e)
	v.Byte(byte(window))
	p := env.ConnPlayer(v)
	if p == nil {
		e.errorf("SendContainer: Zu dieser Verbindung geh\xf6rt kein Spieler.\n")
		return
	}
	con := env.OpenContainer(p, window)
	if !env.Exists(con) {
		e.errorf("SendContainer: Container %d existiert nicht.\n", window)
		return
	}
	t := env.Type(con)
	id := uint16(t.ID())
	if t.HasFlag(item.FlagDisguise) {
		id = uint16(t.Attribute(item.AttrDisguiseTarget))
	}
	v.Word(id)
	if name, ok := t.Name(-1); ok {
		sendString(v, name)
	} else {
		e.errorf("SendString: String ist NULL.\n")
	}
	v.Byte(byte(t.Attribute(item.AttrCapacity)))
	up := byte(0) // há um container acima (não o campo nem o corpo)
	if pt := env.Type(env.Container(con)).ID(); pt != 0 && (pt < firstBodyPosition || pt > lastBodyPosition) {
		up = 1
	}
	v.Byte(up)
	v.Byte(byte(min(env.CountInContainer(con), maxContainerItems)))
	obj := env.FirstContainerObject(con)
	for n := 0; obj != world.None && n < maxContainerItems; n++ {
		sendItem(v, obj, env)
		obj = env.Next(obj)
	}
	v.Finish()
}

// SendCreateInContainer põe obj na janela.
//
// origin: SendCreateInContainer @0x080cef60 (sending.c)
func (e *Encoder) SendCreateInContainer(v Viewer, window int32, obj world.Object, env ItemEnv) {
	if !v.Begin() {
		return
	}
	if !env.Exists(obj) {
		e.errorf("SendCreateInContainer: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	v.Byte(0x70)
	v.Byte(byte(window))
	sendItem(v, obj, env)
	v.Finish()
}

// SendChangeInContainer troca obj na janela (pela posição; além da 36ª,
// nada vai).
//
// origin: SendChangeInContainer @0x080cf2d0 (sending.c)
func (e *Encoder) SendChangeInContainer(v Viewer, window int32, obj world.Object, env ItemEnv) {
	if !v.Begin() {
		return
	}
	if !env.Exists(obj) {
		e.errorf("SendChangeInContainer: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	n := env.RNum(obj)
	if n >= maxContainerItems {
		return
	}
	v.Byte(0x71)
	v.Byte(byte(window))
	v.Byte(byte(n))
	sendItem(v, obj, env)
	v.Finish()
}

// SendDeleteInContainer tira obj da janela.
//
// origin: SendDeleteInContainer @0x080cf6b0 (sending.c)
func (e *Encoder) SendDeleteInContainer(v Viewer, window int32, obj world.Object, env ItemEnv) {
	if !v.Begin() {
		return
	}
	if !env.Exists(obj) {
		e.errorf("SendDeleteInContainer: \xdcbergebenes Objekt existiert nicht.\n")
		return
	}
	n := env.RNum(obj)
	if n >= maxContainerItems {
		return
	}
	v.Byte(0x72)
	v.Byte(byte(window))
	v.Byte(byte(n))
	v.Finish()
}

// SendBodyInventory manda as posições ocupadas do corpo do jogador id.
//
// origin: SendBodyInventory @0x080cf7f0 (sending.c)
func (e *Encoder) SendBodyInventory(v Viewer, id uint32, env ItemEnv) {
	for pos := int32(firstBodyPosition); pos <= lastBodyPosition; pos++ {
		if obj := env.BodyObject(id, pos); obj != world.None {
			e.SendSetInventory(v, pos, obj, env)
		}
	}
}

// SendSetInventory põe obj na posição do corpo.
//
// origin: SendSetInventory @0x080cf860 (sending.c)
func (e *Encoder) SendSetInventory(v Viewer, pos int32, obj world.Object, env ItemEnv) {
	if !v.Begin() {
		return
	}
	v.Byte(0x78)
	v.Byte(byte(pos))
	if !env.Exists(obj) {
		e.errorf("SendSetInventory: Objekt existiert nicht.\n")
		return
	}
	sendItem(v, obj, env)
	v.Finish()
}

// sendTradeObjects escreve obj e, se é um container, o que tem dentro
// (recursivamente).
//
// origin: SendTradeObjects @0x080cfca0 (sending.c)
func sendTradeObjects(v Viewer, obj world.Object, env ItemEnv) {
	if !env.Exists(obj) {
		return
	}
	sendItem(v, obj, env)
	if !env.Type(obj).HasFlag(item.FlagContainer) {
		return
	}
	for o := env.FirstContainerObject(obj); o != world.None; o = env.Next(o) {
		sendTradeObjects(v, o, env)
	}
}

// SendTradeOffer manda a oferta de troca (own: a do próprio jogador): o
// nome, quantos objetos e os objetos.
//
// origin: SendTradeOffer @0x080cfff0 (sending.c)
func (e *Encoder) SendTradeOffer(v Viewer, name string, own bool, obj world.Object, env ItemEnv) {
	if !v.Begin() {
		return
	}
	op := byte(0x7e)
	if own {
		op = 0x7d
	}
	v.Byte(op)
	sendString(v, name)
	if !env.Exists(obj) {
		e.errorf("SendTradeOffer: Objekt existiert nicht.\n")
		return
	}
	v.Byte(byte(env.CountAll(obj)))
	sendTradeObjects(v, obj, env)
	v.Finish()
}

// creatureUpdate manda uma atualização da criatura id: o código, o id e o
// que write escreve; a criatura que não existe é o erro.
func (e *Encoder) creatureUpdate(v Viewer, op byte, id uint32, fn string, find func(uint32) *creature.Creature,
	write func(c *creature.Creature)) {
	if !v.Begin() {
		return
	}
	v.Byte(op)
	v.Quad(id)
	c := find(id)
	if c == nil {
		e.errorf("%s: Kreatur %d existiert nicht.\n", fn, int32(id))
		return
	}
	write(c)
	v.Finish()
}

// SendCreatureHealth manda a vida da criatura.
//
// origin: SendCreatureHealth @0x080d2100 (sending.c)
func (e *Encoder) SendCreatureHealth(v Viewer, id uint32, env ItemEnv) {
	e.creatureUpdate(v, 0x8c, id, "SendCreatureHealth", env.CreatureByID, func(c *creature.Creature) {
		v.Byte(byte(env.Health(c)))
	})
}

// SendCreatureLight manda a luz da criatura.
//
// origin: SendCreatureLight @0x080d22a0 (sending.c)
func (e *Encoder) SendCreatureLight(v Viewer, id uint32, env ItemEnv) {
	e.creatureUpdate(v, 0x8d, id, "SendCreatureLight", env.CreatureByID, func(c *creature.Creature) {
		brightness, color := env.Light(c)
		v.Byte(byte(brightness))
		v.Byte(byte(color))
	})
}

// SendCreatureOutfit manda a roupa da criatura.
//
// origin: SendCreatureOutfit @0x080d24b0 (sending.c)
func (e *Encoder) SendCreatureOutfit(v Viewer, id uint32, env ItemEnv) {
	e.creatureUpdate(v, 0x8e, id, "SendCreatureOutfit", env.CreatureByID, func(c *creature.Creature) {
		v.Word(uint16(c.Outfit.ID))
		if c.Outfit.ID != 0 {
			v.Text(string(c.Outfit.Colors[:]))
		} else {
			v.Word(c.Outfit.ObjectType)
		}
	})
}

// SendCreatureSpeed manda a velocidade da criatura.
//
// origin: SendCreatureSpeed @0x080d2720 (sending.c)
func (e *Encoder) SendCreatureSpeed(v Viewer, id uint32, env ItemEnv) {
	e.creatureUpdate(v, 0x8f, id, "SendCreatureSpeed", env.CreatureByID, func(c *creature.Creature) {
		v.Word(uint16(env.Speed(c)))
	})
}

// SendCreatureSkull manda a caveira do jogador id, vista pelo jogador da
// conexão.
//
// origin: SendCreatureSkull @0x080d28f0 (sending.c)
func (e *Encoder) SendCreatureSkull(v Viewer, id uint32, env ItemEnv) {
	e.creatureUpdate(v, 0x90, id, "SendCreatureSkull", env.PlayerByID, func(c *creature.Creature) {
		v.Byte(env.PlayerkillingMark(c, v))
	})
}

// SendCreatureParty manda a marca de party do jogador id.
//
// origin: SendCreatureParty @0x080d2aa0 (sending.c)
func (e *Encoder) SendCreatureParty(v Viewer, id uint32, env ItemEnv) {
	e.creatureUpdate(v, 0x91, id, "SendCreatureParty", env.PlayerByID, func(c *creature.Creature) {
		v.Byte(env.PartyMark(c, v))
	})
}
