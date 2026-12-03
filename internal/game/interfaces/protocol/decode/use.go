package decode

import (
	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
)

// Usar um objeto com outro e numa criatura (receiving.c, fatia 3b).

// UseEnv é o mundo de usar com outro.
type UseEnv interface {
	CreatureByID(id uint32) *creature.Creature // GetCreature(id)
	ViewOrigin(c Conn) (dx, dy int32)          // a metade da janela de visão da conexão
	ToDoUseObjects(p *creature.Creature, count uint8, obj, obj2 world.Object) error
}

const (
	cmdUseTwoObjects  = 0x83
	cmdUseOnCreature  = 0x84
	resultOutOfRange  = 5 // Destination is out of range.
	resultNotPossible = 1 // Sorry, not possible.
)

// CUseTwoObjects usa o objeto (de MULTIUSE) com o segundo.
//
// origin: CUseTwoObjects @0x080d8fa0 (receiving.c)
func (m Commands) CUseTwoObjects(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CUseTwoObjects: Connection ist NULL.\n")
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
	x2, y2, z2, t2, err := m.objectPoint(rb)
	if err != nil {
		return err
	}
	rnum2, err := rb.ReadByte()
	if err != nil {
		return err
	}
	if !m.visibleSource(cmdUseTwoObjects, c, x, y, z) || m.isNone(t) || !m.Objects.HasFlag(t, item.FlagMultiUse) {
		return nil
	}
	if !m.visibleSource(cmdUseTwoObjects, c, x2, y2, z2) || m.isNone(t2) {
		return nil
	}
	p := m.Env.Player(c)
	if p == nil {
		return nil
	}
	return m.action(c, p, true, false, func() error {
		m.Objects.ToDoWait(p, useWait)
		return m.Objects.ToDoUse(p, 2, x, y, z, t, rnum, 0, x2, y2, z2, t2, rnum2)
	})
}

// CUseOnCreature usa o objeto na criatura (um monstro ou NPC, ao alcance da
// janela de visão).
// QUIRK: usar num jogador não faz nada (o tipo PLAYER é recusado em
// silêncio).
//
// origin: CUseOnCreature @0x080d93d0 (receiving.c)
func (m Commands) CUseOnCreature(c Conn, rb *stream.ReadBuffer) error {
	if c == nil {
		m.errorf("CUseOnCreature: Connection ist NULL.\n")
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
	target, err := rb.ReadQuad()
	if err != nil {
		return err
	}
	if !m.visibleSource(cmdUseOnCreature, c, x, y, z) || m.isNone(t) {
		return nil
	}
	cr := m.Use.CreatureByID(target)
	if cr == nil {
		return nil
	}
	pos := cr.Position
	if !m.CheckVisibility(cmdUseOnCreature, c, pos.X, pos.Y, pos.Z) || cr.Type == creature.TypePlayer {
		return nil
	}
	p := m.Env.Player(c)
	if p == nil {
		return nil
	}
	dx, dy := m.Use.ViewOrigin(c)
	if abs(p.Position.X-pos.X) >= dx || abs(p.Position.Y-pos.Y) >= dy {
		m.Env.SendResult(c, resultOutOfRange)
		return nil
	}
	obj := m.Env.GetObject(p.ID, x, y, z, int32(rnum), t)
	if !m.Env.ObjectExists(obj) || !m.Env.ObjectExists(cr.Object) {
		m.Env.SendResult(c, resultNotPossible)
		return nil
	}
	return m.action(c, p, true, false, func() error {
		m.Objects.ToDoWait(p, useWait)
		return m.Use.ToDoUseObjects(p, 2, obj, cr.Object)
	})
}

func abs(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}
