package player

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/skill"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
	"github.com/brunoofgod/go-tibia772/internal/kernel/text"
)

// Os direitos de capacidade (RIGHT).
const (
	RightUnlimitedCapacity Right = 65 // UNLIMITED_CAPACITY
	RightZeroCapacity      Right = 66 // ZERO_CAPACITY
)

// As posições do corpo (1–10) e o fim da lista do inventário gravado.
const (
	bodyFirst        = 1
	bodyLast         = 10
	bodyContainer    = 3 // a mochila
	bodyArmor        = 4
	bodyRightHand    = 5
	bodyLeftHand     = 6
	inventoryEnd     = 0xff
	inventoryBufSize = 0x4000
)

// LoadInventory põe no corpo o inventário gravado, mandando ao cliente
// cada posição que ficou ocupada. Um personagem sem inventário gravado
// ganha o inicial (arma, escudo, armadura e a mochila com comida) se
// defaultInventory, se ainda não tem vocação e se não tem ZERO_CAPACITY.
// origin: TPlayer::LoadInventory @0x080abac0 (crplayer.c)
func (p *Player) LoadInventory(defaultInventory bool) {
	d := p.Data
	if d == nil {
		p.errorf("TPlayer::LoadInventory: PlayerData ist NULL.\n")
		return
	}
	info := p.Env.Objects()
	if d.Inventory == nil {
		if p.Profession != 0 || p.Env.CheckRight(p.ID, RightZeroCapacity) || !defaultInventory {
			return
		}
		if r := p.createDefaultInventory(); r != result.NoError {
			p.errorf("TPlayer::LoadInventory: Exception %d beim Erstellen des Standard-Inventorys.\n", r)
		}
		return
	}
	buf := stream.NewReadBuffer(d.Inventory)
	for {
		pos, err := buf.ReadByte()
		if err == nil && pos != inventoryEnd {
			err = info.Store.LoadObjects(buf, info.BodyContainer(p.ID, int32(pos)))
		}
		if err != nil {
			p.errorf("TPlayer::LoadInventory: Kann Inventory von Spieler %s nicht lesen.\n", p.Name)
			p.errorf("# Fehler: %s\n", err)
			return
		}
		if pos == inventoryEnd {
			return
		}
		if obj := info.BodyObject(p.ID, int32(pos)); obj != world.None {
			p.Env.SendSetInventory(p, int32(pos), obj)
		}
	}
}

// createDefaultInventory cria o inventário inicial; para no primeiro
// RESULT.
func (p *Player) createDefaultInventory() result.Result {
	info := p.Env.Objects()
	create := func(m item.SpecialMeaning, pos int32) (world.Object, result.Result) {
		t := info.Catalog.SpecialObject(m)
		return p.Env.Create(info.BodyContainer(p.ID, pos), t, 0)
	}
	armor := item.MeaningInventoryBodyFemale
	if p.Sex == 1 {
		armor = item.MeaningInventoryBodyMale
	}
	for _, c := range []struct {
		m   item.SpecialMeaning
		pos int32
	}{{item.MeaningInventoryRightHand, bodyRightHand}, {item.MeaningInventoryLeftHand, bodyLeftHand}, {armor, bodyArmor}} {
		if _, r := create(c.m, c.pos); r != result.NoError {
			return r
		}
	}
	bag, r := create(item.MeaningInventoryContainer, bodyContainer)
	if r != result.NoError {
		return r
	}
	_, r = p.Env.Create(bag, info.Catalog.SpecialObject(item.MeaningInventoryFood), 1)
	return r
}

// SaveInventory grava em Data o que o corpo tem, posição a posição (a
// posição e a lista de objetos dela), terminando em 0xff. Um corpo vazio
// (ou uma criatura sem objeto) fica sem inventário gravado.
//
// Não reproduzido: a mensagem de uma falha de SaveObjects, que o original
// escreve com um %s sem argumento. Não acontece: as posições gravadas
// existem e o buffer cresce.
//
// origin: TPlayer::SaveInventory @0x080abdf0 (crplayer.c)
func (p *Player) SaveInventory() {
	d := p.Data
	if d == nil {
		p.errorf("TPlayer::SaveInventory: PlayerData ist NULL.\n")
		return
	}
	d.Inventory = nil
	if p.Object == world.None {
		return
	}
	info := p.Env.Objects()
	w := stream.NewDynamicWriteBuffer(inventoryBufSize)
	for pos := int32(bodyFirst); pos <= bodyLast; pos++ {
		obj := info.BodyObject(p.ID, pos)
		if !info.Store.Exists(obj) {
			continue
		}
		_ = w.WriteByte(byte(pos))
		if err := info.Store.SaveObjects(obj, w, false); err != nil {
			p.errorf("TPlayer::SaveInventory: Kann Inventory von Spieler %s nicht schreiben.\n", p.Name)
			p.errorf("# Fehler: %s\n", err)
			return
		}
	}
	if w.Position() == 0 {
		return
	}
	_ = w.WriteByte(inventoryEnd)
	d.Inventory = append([]byte{}, w.Bytes()...)
}

// tradePartner é o parceiro que oferece algo a p também (nil se não há).
func (p *Player) tradePartner() *Player {
	q := p.findPlayer(p.TradePartner)
	if q == nil || q.TradeObject == world.None || q.TradePartner != p.ID {
		return nil
	}
	return q
}

// InspectTrade devolve o objeto número pos da oferta (a própria, ou a do
// parceiro se ele também oferece a p), contando cada objeto e o que há
// dentro dele em profundidade; NONE se não há.
// origin: TPlayer::InspectTrade @0x080aca70 (crplayer.c)
func (p *Player) InspectTrade(own bool, pos int32) world.Object {
	if p.TradeObject == world.None {
		return world.None
	}
	obj := p.TradeObject
	if !own {
		if p.TradePartner == 0 {
			return world.None
		}
		q := p.tradePartner()
		if q == nil {
			return world.None
		}
		obj = q.TradeObject
	}
	info := p.Env.Objects()
	for obj != world.None && pos > 0 {
		if n := info.CountAll(obj); pos < n {
			pos--
			obj = info.Store.FirstInContainer(obj)
		} else {
			pos -= n
			obj = info.Store.Next(obj)
		}
	}
	return obj
}

// tradeMessage é o modo da mensagem "Trade cancelled.".
const tradeMessage = 0x17

// RejectTrade desiste da troca; o parceiro que oferecia a p é avisado.
//
// QUIRK: o próprio cliente não recebe o SendCloseTrade.
//
// origin: TPlayer::RejectTrade @0x080ad5e0 (crplayer.c)
func (p *Player) RejectTrade() {
	if p.TradeObject == world.None {
		return
	}
	p.TradeObject = world.None
	q := p.findPlayer(p.TradePartner)
	if q == nil || q.TradeObject == world.None || q.TradePartner != p.ID {
		return
	}
	q.TradeObject = world.None
	p.Env.SendCloseTrade(q)
	p.Env.SendMessage(q, tradeMessage, "Trade cancelled.")
}

// AcceptTrade aceita a troca. Quando os dois aceitaram, confere cada
// oferta (alcançável, que se move e se leva, o peso que quem recebe
// aguenta sem a oferta dele, se ela está com ele, o lugar no corpo dele)
// e troca os objetos, passando pelo chão de cada um. Uma oferta que não
// passa manda o RESULT (o peso e a falta de lugar a quem recebe; o resto
// a quem oferece) e desfaz a troca.
//
// O lugar: um objeto com MOVEMENTEVENT vai primeiro para um container do
// corpo (que não seja a oferta de quem recebe e tenha espaço, sem contar
// essa oferta) e depois para uma posição vazia (CheckInventoryPlace); os
// outros, o contrário.
//
// origin: TPlayer::AcceptTrade @0x080acbd0 (crplayer.c)
func (p *Player) AcceptTrade() {
	if p.TradeObject == world.None {
		return
	}
	q := p.findPlayer(p.TradePartner)
	if q == nil || q.TradeObject == world.None || q.TradePartner != p.ID {
		return
	}
	p.TradeAccepted = true
	if !q.TradeAccepted {
		return
	}
	players := [2]*Player{p, q}
	obj := [2]world.Object{p.TradeObject, q.TradeObject}
	var con [2]world.Object
	for i := range 2 {
		if r := p.tradePlace(players, obj, &con, i); r != result.NoError {
			to := players[i]
			if r == result.TooHeavy || r == result.NoRoom {
				to = players[1-i]
			}
			p.Env.SendResult(to, int32(r))
			p.closeTrade(q)
			return
		}
	}
	p.closeTrade(q)
	st := p.Env.Store()
	t0, t1 := st.Type(obj[0]).ID(), st.Type(obj[1]).ID()
	// os passos: cada oferta vai para o chão do outro e dali para o corpo
	steps := [4]struct {
		obj  world.Object
		dest func() world.Object
	}{
		{obj[0], func() world.Object { return st.MapContainerOf(q.Object) }},
		{obj[1], func() world.Object { return st.MapContainerOf(p.Object) }},
		{obj[0], func() world.Object { return con[1] }},
		{obj[1], func() world.Object { return con[0] }},
	}
	for k, s := range steps {
		if r := p.Env.Move(0, s.obj, s.dest(), -1, world.None); r != result.NoError {
			p.errorf("TPlayer::AcceptTrade: Exception %d bei Schritt %d.\n", r, k+1)
			p.errorf("# Handelspartner: %s und %s\n", p.Name, q.Name)
			p.errorf("# Objekte: %d gegen %d an [%d,%d,%d]\n", t0, t1, p.Position.X, p.Position.Y, p.Position.Z)
			p.errorf("# Zielcontainer: %d und %d\n", st.Type(con[0]).ID(), st.Type(con[1]).ID())
			return
		}
	}
}

// closeTrade encerra a troca dos dois lados.
func (p *Player) closeTrade(q *Player) {
	p.TradeObject, q.TradeObject = world.None, world.None
	p.Env.SendCloseTrade(p)
	p.Env.SendCloseTrade(q)
}

// tradePlace confere a oferta i e acha o lugar dela no corpo de quem
// recebe (con[1-i]).
func (p *Player) tradePlace(players [2]*Player, obj [2]world.Object, con *[2]world.Object, i int) result.Result {
	info := p.Env.Objects()
	st := info.Store
	giver, recv := players[i], players[1-i]
	o, leaving := obj[i], obj[1-i]
	if !info.Accessible(giver.ID, o, 1) {
		return result.NotAccessible
	}
	t := st.Type(o)
	if t.HasFlag(item.FlagUnmove) {
		return result.NotMovable
	}
	if !t.HasFlag(item.FlagTake) {
		return result.NotTakable
	}
	if p.Env.CheckRight(recv.ID, RightZeroCapacity) {
		return result.TooHeavy
	}
	if !p.Env.CheckRight(recv.ID, RightUnlimitedCapacity) {
		carry := recv.Skills.Skills[skill.NrCarry]
		if carry == nil {
			p.errorf("TPlayer::AcceptTrade: Skill CARRYSTRENGTH existiert nicht.\n")
			return result.Error
		}
		weight := info.InventoryWeight(recv.ID) + info.CompleteWeight(o)
		if info.CreatureID(leaving) == recv.ID { // a oferta dele sai do corpo
			weight -= info.CompleteWeight(leaving)
		}
		if weight > carry.Get()*100 {
			return result.TooHeavy
		}
	}
	movement := st.Type(o).HasFlag(item.FlagMovementEvent)
	for _, first := range []bool{true, false} { // first == movement: os containers
		for pos := int32(bodyFirst); pos <= bodyLast; pos++ {
			body := info.BodyObject(recv.ID, pos)
			if first != movement {
				if body == world.None &&
					p.Env.CheckInventoryPlace(t, info.BodyContainer(recv.ID, pos), leaving) == result.NoError {
					con[1-i] = info.BodyContainer(recv.ID, pos)
				}
			} else if body != world.None && st.Type(body).HasFlag(item.FlagContainer) && body != leaving {
				n := info.CountInContainer(body)
				if st.Container(leaving) == body {
					n--
				}
				if n < int32(st.Type(body).Attribute(item.AttrCapacity)) {
					con[1-i] = body
				}
			}
			if con[1-i] != world.None {
				return result.NoError
			}
		}
	}
	return result.NoRoom
}

// Regenerate é o que o personagem recupera dormindo, ao entrar no jogo
// numa cama com o nome dele: a cada 15 s fora, 1 de mana e 1/4 de vida
// (até o que a comida guardada paga, 3 por ponto), e 1 de alma a cada
// 15 min. Depois a cama é usada (arrumada).
// origin: TPlayer::Regenerate @0x080ae6c0 (crplayer.c)
func (p *Player) Regenerate() {
	st := p.Env.Store()
	bed := st.FirstObject(p.Position.X, p.Position.Y, p.Position.Z)
	for bed != world.None && !st.Type(bed).HasFlag(item.FlagBed) {
		bed = st.Next(bed)
	}
	if bed == world.None {
		p.errorf("TPlayer::Regenerate: Bett nicht gefunden.\n")
		return
	}
	if !st.Type(bed).HasFlag(item.FlagText) {
		p.errorf("TPlayer::Regenerate: Bett tr\xe4gt keinen Text.\n")
		return
	}
	n := st.Attribute(bed, item.InstanceTextString)
	if n == 0 {
		return
	}
	owner, _ := st.Text(n)
	if text.CompareFold(owner, p.Name, -1) != 0 {
		return
	}
	var away int32
	if d := p.Data; d != nil && d.LastLogoutTime != 0 {
		away = int32(p.Env.Now()) - d.LastLogoutTime
	}
	sk := p.Skills
	fed := sk.Skills[skill.NrFed]
	if k := min(away/15, fed.TimerValue()/3); k > 0 {
		sk.Skills[skill.NrHitpoints].Change(k / 4)
		sk.Skills[skill.NrMana].Change(k)
		sk.SetTimer(skill.NrFed, fed.TimerValue()-3*k, 0, 0, -1)
	}
	if away >= 900 {
		sk.Skills[skill.NrSoulpoints].Change(away / 900)
	}
	if r := p.Env.UseObjects(0, bed, bed); r != result.NoError {
		p.errorf("TPlayer::Regenerate: Exception %d beim Aufr\xe4umen des Bettes.\n", r)
	}
}
