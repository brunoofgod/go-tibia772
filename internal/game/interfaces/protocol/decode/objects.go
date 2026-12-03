package decode

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
)

// Os objetos: mover, trocar, usar, virar e os containers (receiving.c,
// fatia 3a).

// ObjectEnv é o mundo dos comandos de objeto.
type ObjectEnv interface {
	HasFlag(t item.ObjectType, f item.Flag) bool // ObjectType::getFlag
	ToDoMove(p *creature.Creature, x, y, z int32, t item.ObjectType, rnum uint8, dx, dy, dz int32, count uint8) error
	ToDoTrade(p *creature.Creature, x, y, z int32, t item.ObjectType, rnum uint8, partner uint32) error
	ToDoWait(p *creature.Creature, ms int32)
	ToDoUse(p *creature.Creature, count uint8, x, y, z int32, t item.ObjectType, rnum, extra uint8,
		x2, y2, z2 int32, t2 item.ObjectType, rnum2 uint8) error
	ToDoTurn(p *creature.Creature, x, y, z int32, t item.ObjectType, rnum uint8) error
	InspectTrade(p *creature.Creature, own bool, pos int32) world.Object
	AcceptTrade(p *creature.Creature)
	RejectTrade(p *creature.Creature)
	OpenContainer(p *creature.Creature, window int32) world.Object
	SetOpenContainer(p *creature.Creature, window int32, obj world.Object)
	Container(obj world.Object) world.Object // Object::getContainer
	TypeID(obj world.Object) int32           // Object::getObjectType
	SendContainer(c Conn, window int32)
	SendCloseContainer(c Conn, window int32)
}

// Os comandos de objeto (para o log das coordenadas).
const (
	cmdMoveObject  = 0x78
	cmdTradeObject = 0x7d
	cmdUseObject   = 0x82
	cmdTurnObject  = 0x85
	useWait        = 100 // ms antes de usar ou virar
	maxWindow      = 15  // as janelas de container: 0 a 15
	firstBody      = 1   // os tipos das posições do corpo: 1 a 10
	lastBody       = 10
)

// objectPoint lê as coordenadas e o tipo de um objeto: x(2) y(2) z o
// tipo(2).
func (m Commands) objectPoint(rb *stream.ReadBuffer) (x, y, z int32, t item.ObjectType, err error) {
	if x, y, z, err = readPoint(rb); err != nil {
		return
	}
	w, err := rb.ReadWord()
	if err != nil {
		return
	}
	return x, y, z, m.GetObjectType(w), nil
}

// visibleSource confere as coordenadas da origem (as do mapa também
// visíveis).
func (m Commands) visibleSource(cmd int32, c Conn, x, y, z int32) bool {
	if !m.CheckSpecialCoordinates(cmd, x, y, z, false) {
		return false
	}
	return x == specialX || m.CheckVisibility(cmd, c, x, y, z)
}

// isNone diz se o tipo é o 0 (o que GetObjectType dá ao que não existe).
func (m Commands) isNone(t item.ObjectType) bool { return t.ID() == m.Env.ObjectType(0).ID() }

// action roda uma ação da fila e começa; o RESULT volta ao cliente (o 0
// não, com skipZero) e o jogador espera.
func (m Commands) action(c Conn, p *creature.Creature, clear, skipZero bool, run func() error) error {
	err := run()
	if err == nil {
		err = m.Env.ToDoStart(p)
	}
	r, ok := caught(err)
	if !ok {
		return err
	}
	if skipZero && r == 0 {
		return nil
	}
	if clear {
		if _, err := m.Env.ToDoClear(p); err != nil {
			return err
		}
	}
	m.Env.SendResult(c, r)
	m.Env.ToDoYield(p)
	return nil
}

// CMoveObject move o objeto (ou parte da pilha) da origem ao destino.
// QUIRK: o rnum das coordenadas do mapa é sempre 1, qualquer que seja o do
// cliente; o RESULT 0 não volta ao cliente.
//
// origin: CMoveObject @0x080d8540 (receiving.c)
func (m Commands) CMoveObject(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CMoveObject: Connection ist NULL.\n")
		return nil
	}
	x, y, z, t, err := m.objectPoint(rb)
	if err != nil {
		return err
	}
	rnum, err := rb.ReadByte()
	if err != nil {
		return err
	}
	dx, dy, dz, err := readPoint(rb)
	if err != nil {
		return err
	}
	count, err := rb.ReadByte()
	if err != nil {
		return err
	}
	if x != specialX {
		rnum = 1
	}
	if !m.visibleSource(cmdMoveObject, c, x, y, z) || !m.CheckSpecialCoordinates(cmdMoveObject, dx, dy, dz, true) {
		return nil
	}
	if dx != specialX && !m.CheckVisibility(cmdMoveObject, c, dx, dy, dz) {
		return nil
	}
	if m.isNone(t) || (m.Objects.HasFlag(t, item.FlagCumulative) && count == 0) {
		return nil
	}
	p := m.Env.Player(c)
	if p == nil {
		return nil
	}
	return m.action(c, p, false, true, func() error {
		return m.Objects.ToDoMove(p, x, y, z, t, rnum, dx, dy, dz, count)
	})
}

// CTradeObject oferece o objeto em troca ao jogador partner.
// QUIRK: como em CMoveObject, o rnum do mapa é 1 e o RESULT 0 não volta.
//
// origin: CTradeObject @0x080d88e0 (receiving.c)
func (m Commands) CTradeObject(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CTradeObject: Connection ist NULL.\n")
		return nil
	}
	x, y, z, t, err := m.objectPoint(rb)
	if err != nil {
		return err
	}
	rnum, err := rb.ReadByte()
	if err != nil {
		return err
	}
	partner, err := rb.ReadQuad()
	if err != nil {
		return err
	}
	if x != specialX {
		rnum = 1
	}
	if !m.visibleSource(cmdTradeObject, c, x, y, z) || m.isNone(t) {
		return nil
	}
	p := m.Env.Player(c)
	if p == nil {
		return nil
	}
	return m.action(c, p, false, true, func() error {
		return m.Objects.ToDoTrade(p, x, y, z, t, rnum, partner)
	})
}

// CInspectTrade olha um objeto da troca: de quem (o byte 0 é o próprio) e
// a posição.
//
// origin: CInspectTrade @0x080d8b40 (receiving.c)
func (m Commands) CInspectTrade(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CInspectTrade: Connection ist NULL.\n")
		return nil
	}
	side, err := rb.ReadByte()
	if err != nil {
		return err
	}
	pos, err := rb.ReadByte()
	if err != nil {
		return err
	}
	p := m.Env.Player(c)
	if p == nil {
		return nil
	}
	obj := m.Objects.InspectTrade(p, side == 0, int32(pos))
	if !m.Env.ObjectExists(obj) {
		return nil
	}
	err = m.Env.Look(p.ID, obj)
	if r, ok := caught(err); ok {
		m.Env.SendResult(c, r)
		return nil
	}
	return err
}

// CAcceptTrade aceita a troca.
//
// origin: CAcceptTrade @0x080d8c50 (receiving.c)
func (m Commands) CAcceptTrade(c Conn) {
	if c == nil {
		m.errorf("CAcceptTrade: Connection ist NULL.\n")
		return
	}
	if p := m.Env.Player(c); p != nil {
		m.Objects.AcceptTrade(p)
	}
}

// CRejectTrade recusa a troca.
//
// origin: CRejectTrade @0x080d8c90 (receiving.c)
func (m Commands) CRejectTrade(c Conn) {
	if c == nil {
		m.errorf("CRejectTrade: Connection ist NULL.\n")
		return
	}
	if p := m.Env.Player(c); p != nil {
		m.Objects.RejectTrade(p)
	}
}

// CUseObject usa o objeto (não os de usar com outro); o byte extra é a
// janela onde abrir um container (até 15).
//
// origin: CUseObject @0x080d8cd0 (receiving.c)
func (m Commands) CUseObject(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CUseObject: Connection ist NULL.\n")
		return nil
	}
	x, y, z, t, err := m.objectPoint(rb)
	if err != nil {
		return err
	}
	rnum, err := rb.ReadByte()
	if err != nil {
		return err
	}
	extra, err := rb.ReadByte()
	if err != nil {
		return err
	}
	if !m.visibleSource(cmdUseObject, c, x, y, z) || m.isNone(t) || m.Objects.HasFlag(t, item.FlagMultiUse) {
		return nil
	}
	if m.Objects.HasFlag(t, item.FlagContainer) && extra > maxWindow {
		return nil
	}
	p := m.Env.Player(c)
	if p == nil {
		return nil
	}
	return m.action(c, p, true, false, func() error {
		m.Objects.ToDoWait(p, useWait)
		none := m.Env.ObjectType(0)
		return m.Objects.ToDoUse(p, 1, x, y, z, t, rnum, extra, 0, 0, 0, none, 0)
	})
}

// CTurnObject vira o objeto.
//
// origin: CTurnObject @0x080d9840 (receiving.c)
func (m Commands) CTurnObject(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CTurnObject: Connection ist NULL.\n")
		return nil
	}
	x, y, z, t, err := m.objectPoint(rb)
	if err != nil {
		return err
	}
	rnum, err := rb.ReadByte()
	if err != nil {
		return err
	}
	if !m.visibleSource(cmdTurnObject, c, x, y, z) || m.isNone(t) {
		return nil
	}
	p := m.Env.Player(c)
	if p == nil {
		return nil
	}
	return m.action(c, p, true, false, func() error {
		m.Objects.ToDoWait(p, useWait)
		return m.Objects.ToDoTurn(p, x, y, z, t, rnum)
	})
}

// readWindow lê a janela de container (até 15) e o jogador.
func (m Commands) readWindow(c Conn, rb *stream.ReadBuffer) (int32, *creature.Creature, error) {
	b, err := rb.ReadByte()
	if err != nil {
		return 0, nil, err
	}
	if int32(b) > maxWindow {
		return 0, nil, nil
	}
	return int32(b), m.Env.Player(c), nil
}

// closeWindow fecha a janela no jogador e no cliente.
func (m Commands) closeWindow(c Conn, p *creature.Creature, window int32) {
	m.Objects.SetOpenContainer(p, window, world.None)
	m.Objects.SendCloseContainer(c, window)
}

// CCloseContainer fecha a janela.
//
// origin: CCloseContainer @0x080d9a90 (receiving.c)
func (m Commands) CCloseContainer(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CCloseContainer: Connection ist NULL.\n")
		return nil
	}
	window, p, err := m.readWindow(c, rb)
	if err != nil || p == nil {
		return err
	}
	m.closeWindow(c, p, window)
	return nil
}

// CUpContainer mostra na janela o container de fora; se ele é o mapa ou o
// corpo, fecha a janela.
//
// origin: CUpContainer @0x080d9b20 (receiving.c)
func (m Commands) CUpContainer(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CUpContainer: Connection ist NULL.\n")
		return nil
	}
	window, p, err := m.readWindow(c, rb)
	if err != nil || p == nil {
		return err
	}
	con := m.Objects.OpenContainer(p, window)
	if con == world.None {
		return nil
	}
	up := m.Objects.Container(con)
	if t := m.Objects.TypeID(up); t == 0 || (t >= firstBody && t <= lastBody) {
		m.closeWindow(c, p, window)
		return nil
	}
	m.Objects.SetOpenContainer(p, window, up)
	m.Objects.SendContainer(c, window)
	return nil
}

// CRefreshContainer manda a janela de novo.
//
// origin: CRefreshContainer @0x080d9c80 (receiving.c)
func (m Commands) CRefreshContainer(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CRefreshContainer: Connection ist NULL.\n")
		return nil
	}
	window, p, err := m.readWindow(c, rb)
	if err != nil || p == nil {
		return err
	}
	if m.Objects.OpenContainer(p, window) != world.None {
		m.Objects.SendContainer(c, window)
	}
	return nil
}
