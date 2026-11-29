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
// destrutor virtual, de crnonpl.c) e pedir a leitura de um setor (reader.c);
// para os patches, a limpeza das casas e a saída de uma criatura.
type Refresher struct {
	Op                 *Operator
	Config             world.Config
	RefreshX, RefreshY int32
	DeleteMonster      func(c *creature.Creature)
	LoadSectorOrder    func(x, y, z int32)
	Houses             HouseCleanup
	StartLogout        func(c *creature.Creature, force, stopNow bool) // TCreature::StartLogout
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
		if m.passable(x, y, z) {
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

// HouseCleanup é a limpeza dos campos de casa (houses.c) em volta de um
// patch.
type HouseCleanup interface {
	PrepareCleanup()
	FinishCleanup() error
}

// ApplyPatch aplica um patch ao setor (dentro do mundo): patch é o
// PatchSector de map.c, entre o começo e o fim da limpeza das casas.
// Depois, cada criatura do andar é recolocada: no próprio campo, se ele
// ficou passável (por cima do que o patch pôs); senão num campo livre ao
// lado; sem ele, o NPC volta ao começo, o monstro é apagado e sai do jogo,
// e o jogador fica (com um erro). O erro de gravar um depot na limpeza das
// casas ou do patch interrompe (no original, a exceção sai daqui).
// origin: ApplyPatch @0x08098ec0 (operate.c)
func (m *Refresher) ApplyPatch(sx, sy, sz int32, patch func() error) error {
	c := &m.Config
	if sx < c.SectorXMin || sx > c.SectorXMax || sy < c.SectorYMin || sy > c.SectorYMax ||
		sz < c.SectorZMin || sz > c.SectorZMax {
		return nil
	}
	o := m.Op
	m.Houses.PrepareCleanup()
	if err := patch(); err != nil {
		return err
	}
	if err := m.Houses.FinishCleanup(); err != nil {
		return err
	}
	f := o.Registry.FindAround(16, 16, sx*32+16, sy*32+16, refreshFindAll)
	for id := f.Next(); id != 0; id = f.Next() {
		cr := o.Registry.Get(id)
		if cr == nil {
			o.Log.Error("ApplyPatch: Kreatur existiert nicht.\n")
			continue
		}
		if cr.Position.Z != sz {
			continue
		}
		x, y, z := cr.Position.X, cr.Position.Y, cr.Position.Z
		if m.passable(x, y, z) {
			o.Store.Move(cr.Object, o.Store.MapContainer(x, y, z))
			continue
		}
		var res result.Result
		switch {
		case o.Info.SearchFreeField(&x, &y, &z, 1, 0, false):
			res = o.Move(0, cr.Object, o.Store.MapContainer(x, y, z), -1, false, world.None)
		case cr.Type == creature.TypeMonster:
			o.Log.Print(2, fmt.Sprintf("Monster auf [%d,%d,%d] mu\xdf gel\xf6scht werden.\n", x, y, z))
			if res = o.Delete(cr.Object, -1); res == result.NoError {
				m.StartLogout(cr, false, false)
			}
		case cr.Type == creature.TypeNPC:
			o.Log.Print(2, fmt.Sprintf("NPC auf [%d,%d,%d] mu\xdf auf seinen Start zur\xfcckgesetzt werden.\n", x, y, z))
			res = o.Move(0, cr.Object, o.Store.MapContainer(cr.Start.X, cr.Start.Y, cr.Start.Z), -1, false, world.None)
		default:
			o.errorf("Spieler auf [%d,%d,%d] ist von Patch betroffen.\n", x, y, z)
		}
		if res != result.NoError {
			o.errorf("ApplyPatch: Exception %d beim Neusetzen des Monsters.\n", res)
		}
	}
	return nil
}

// passable: o campo não tem nada intransponível (sem contar as criaturas).
func (m *Refresher) passable(x, y, z int32) bool {
	o := m.Op
	for obj := o.Store.FirstObject(x, y, z); obj != world.None; obj = o.Store.Next(obj) {
		if t := o.Store.Type(obj); !t.IsCreature() && t.HasFlag(item.FlagUnpass) {
			return false
		}
	}
	return true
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
