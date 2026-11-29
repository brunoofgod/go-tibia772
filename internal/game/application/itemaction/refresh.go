package itemaction

import (
	"fmt"

	"github.com/brunoofgod/go-tibia772/internal/game/domain/creature"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/item"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/result"
	"github.com/brunoofgod/go-tibia772/internal/game/domain/world"
	"github.com/brunoofgod/go-tibia772/internal/kernel/stream"
)

// O apodrecimento dos objetos (o cron) e o refresh do mapa (operate.c):
// os setores marcados com Refresh voltam ao que eram, longe dos jogadores,
// e as criaturas que ficam presas no que voltou são tiradas dali.

// Refresher é o refresh do mapa: o Operator, o tamanho do mundo, o cilindro
// da vez (RefreshX, RefreshY) e as portas para apagar um monstro (o
// destrutor virtual, de crnonpl.c) e pedir a leitura de um setor (reader.c).
type Refresher struct {
	Op                 *Operator
	Config             world.Config
	RefreshX, RefreshY int32
	DeleteMonster      func(c *creature.Creature)
	LoadSectorOrder    func(x, y, z int32)
}

const (
	refreshFindPlayers = creature.FindPlayers
	refreshFindAll     = 7
)

// ProcessCron faz expirar os objetos cuja rodada chegou: cada um vira o
// tipo de ExpireTarget (um container é esvaziado antes, até a capacidade
// do tipo novo). Se a troca falha, o objeto é apagado.
// origin: ProcessCronSystem @0x080983f0 (operate.c)
func (o *Operator) ProcessCron() {
	for {
		obj := o.Store.CronCheck()
		if obj == world.None {
			return
		}
		t := o.Store.Type(obj)
		target := o.Catalog.Type(int32(t.Attribute(item.AttrExpireTarget)))
		var res result.Result
		if !t.HasFlag(item.FlagContainer) {
			res = o.ChangeType(obj, target, 0)
		} else {
			remainder := int32(0)
			if target.ID() != 0 && target.HasFlag(item.FlagContainer) {
				remainder = int32(target.Attribute(item.AttrCapacity))
			}
			if res = o.Empty(obj, remainder); res == result.NoError {
				res = o.ChangeType(obj, target, 0)
			}
		}
		if res != result.NoError {
			o.errorf("ProcessCronSystem: Exception %d beim Verwesen von %d.\n", res, o.Store.Type(obj).ID())
			if res := o.Delete(obj, -1); res != result.NoError {
				o.errorf("ProcessCronSystem: Kann Objekt nicht l\xf6schen - Exception %d.\n", res)
			}
		}
	}
}

// Refreshable diz se o setor pode ser renovado: nenhum jogador perto (no
// quadrado de 31 campos em volta do centro) que o veja (acima do chão,
// os andares 0 a 7; abaixo, até 2 andares de distância).
// origin: SectorRefreshable @0x080985b0 (operate.c)
func (m *Refresher) Refreshable(sx, sy, sz int32) bool {
	o := m.Op
	f := o.Registry.FindAround(31, 31, sx*32+16, sy*32+16, refreshFindPlayers)
	for id := f.Next(); id != 0; id = f.Next() {
		c := o.Registry.Get(id)
		if c == nil {
			o.Log.Error("SectorRefreshable: Kreatur existiert nicht.\n")
			continue
		}
		pz := c.Position.Z
		if pz <= 7 && sz <= 7 {
			return false
		}
		if pz > 7 && sz-pz >= -2 && sz-pz <= 2 {
			return false
		}
	}
	return true
}

// RefreshSector renova o setor com os dados (os campos e os objetos) se
// ninguém o vê, e tira as criaturas que ficaram sobre algo intransponível:
// para um campo livre perto; sem campo livre, o NPC volta ao começo, o
// monstro é apagado e o jogador fica (com um erro).
// origin: RefreshSector @0x08098660 (operate.c)
func (m *Refresher) RefreshSector(sx, sy, sz int32, data []byte) {
	if !m.Refreshable(sx, sy, sz) {
		return
	}
	o := m.Op
	o.Store.RefreshSector(sx, sy, sz, stream.NewReadBuffer(data))
	f := o.Registry.FindAround(16, 16, sx*32+16, sy*32+16, refreshFindAll)
	for id := f.Next(); id != 0; id = f.Next() {
		c := o.Registry.Get(id)
		if c == nil {
			o.Log.Error("RefreshSector: Kreatur existiert nicht.\n")
			continue
		}
		if c.Position.Z != sz {
			continue
		}
		x, y, z := c.Position.X, c.Position.Y, c.Position.Z
		free := true
		for obj := o.Store.FirstObject(x, y, z); obj != world.None; obj = o.Store.Next(obj) {
			t := o.Store.Type(obj)
			if !t.IsCreature() && t.HasFlag(item.FlagUnpass) {
				free = false
			}
		}
		if free {
			continue
		}
		var res result.Result
		switch {
		case o.Info.SearchFreeField(&x, &y, &z, 1, 0, false):
			res = o.Move(0, c.Object, o.Store.MapContainer(x, y, z), -1, false, world.None)
		case c.Type == creature.TypeMonster:
			o.Log.Print(2, fmt.Sprintf("Monster auf [%d,%d,%d] mu\xdf gel\xf6scht werden.\n", x, y, z))
			m.DeleteMonster(c)
		case c.Type == creature.TypeNPC:
			o.Log.Print(2, fmt.Sprintf("NPC auf [%d,%d,%d] mu\xdf auf seinen Start zur\xfcckgesetzt werden.\n", x, y, z))
			res = o.Move(0, c.Object, o.Store.MapContainer(c.Start.X, c.Start.Y, c.Start.Z), -1, false, world.None)
		default:
			o.errorf("Spieler auf [%d,%d,%d] ist von Refresh betroffen.\n", x, y, z)
		}
		if res != result.NoError {
			o.errorf("RefreshSector: Exception %d beim Neusetzen des Monsters.\n", res)
		}
	}
}

// RefreshCylinders passa aos próximos cilindros (as colunas de setores de
// todos os andares, linha por linha) e pede a leitura dos setores que
// ninguém vê.
// origin: RefreshCylinders @0x08098df0 (operate.c)
func (m *Refresher) RefreshCylinders() {
	c := &m.Config
	for i := int32(0); i < c.RefreshedCylinders; i++ {
		if m.RefreshX < c.SectorXMax {
			m.RefreshX++
		} else {
			m.RefreshX = c.SectorXMin
			if m.RefreshY < c.SectorYMax {
				m.RefreshY++
			} else {
				m.RefreshY = c.SectorYMin
			}
		}
		for z := c.SectorZMin; z <= c.SectorZMax; z++ {
			if m.Refreshable(m.RefreshX, m.RefreshY, z) {
				m.LoadSectorOrder(m.RefreshX, m.RefreshY, z)
			}
		}
	}
}
